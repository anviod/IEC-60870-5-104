// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package slave

import (
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	log "github.com/anviod/IEC-60870-5-104/helpers/log"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// SlaveSession the slave server session
// receivedASDU couples a decoded ASDU byte slice with the pooled receive
// buffer that backs it. handlerLoop releases the buffer after decoding.
type receivedASDU struct {
	raw   []byte
	frame *protocol.ReceiveFrame
}

type SlaveSession struct {
	config  *protocol.Config
	params  *asdu.Params
	conn    net.Conn
	handler Handler

	rcvASDU  chan receivedASDU           // for received asdu
	sendASDU chan []byte                 // for send asdu
	rcvRaw   chan *protocol.ReceiveFrame // for recvLoop raw slave frame
	sendRaw  chan []byte                 // for sendLoop raw slave frame

	// see subclass 5.1 — Protection against loss and duplication of messages
	seqNoSend uint16 // sequence number of next outbound I-frame
	ackNoSend uint16 // outbound sequence number yet to be confirmed
	seqNoRcv  uint16 // sequence number of next inbound I-frame
	ackNoRcv  uint16 // inbound sequence number yet to be confirmed
	// maps sendTime I-frames to their respective sequence number
	pending []protocol.SeqPending
	//seqManage

	status uint32
	rwMux  sync.RWMutex

	log.Logger

	onConnection   func(asdu.Connect)
	connectionLost func(asdu.Connect)

	wg     sync.WaitGroup
	cancel context.CancelFunc
	ctx    context.Context
}

// RecvLoop feeds t.rcvRaw.
func (sf *SlaveSession) recvLoop() {
	sf.Debug("recvLoop started!")
	defer func() {
		sf.cancel()
		sf.wg.Done()
		sf.Debug("recvLoop stopped!")
	}()

	readFrame := protocol.AcquireReceiveFrame()
	defer protocol.ReleaseReceiveFrame(readFrame)
	for {
		rawData := readFrame.Buffer
		for rdCnt, length := 0, 2; rdCnt < length; {
			byteCount, err := io.ReadFull(sf.conn, rawData[rdCnt:length])
			if err != nil {
				// See: https://github.com/golang/go/issues/4373
				if err != io.EOF && err != io.ErrClosedPipe ||
					strings.Contains(err.Error(), "use of closed network connection") {
					sf.Error("receive failed, %v", err)
					return
				}

				if e, ok := err.(net.Error); ok && !e.Temporary() {
					sf.Error("receive failed, %v", err)
					return
				}

				if byteCount == 0 && err == io.EOF {
					sf.Error("remote connect closed, %v", err)
					return
				}
			}

			rdCnt += byteCount
			if rdCnt == 0 {
				continue
			} else if rdCnt == 1 {
				if rawData[0] != protocol.StartFrame {
					rdCnt = 0
					continue
				}
			} else {
				if rawData[0] != protocol.StartFrame {
					rdCnt, length = 0, 2
					continue
				}
				length = int(rawData[1]) + 2
				if length < protocol.APCICtlFieldSize+2 || length > protocol.APDUSizeMax {
					rdCnt, length = 0, 2
					continue
				}
				if rdCnt == length {
					frame := protocol.AcquireReceiveFrame()
					copy(frame.Buffer, rawData[:length])
					frame.Data = frame.Buffer[:length]
					sf.Debug("RX Raw[% x]", frame.Data)
					select {
					case sf.rcvRaw <- frame:
					case <-sf.ctx.Done():
						protocol.ReleaseReceiveFrame(frame)
						return
					}
				}
			}
		}
	}
}

// sendLoop drains t.SendTime.
func (sf *SlaveSession) sendLoop() {
	sf.Debug("sendLoop started!")
	defer func() {
		sf.cancel()
		sf.wg.Done()
		sf.Debug("sendLoop stopped!")
	}()

	for {
		select {
		case <-sf.ctx.Done():
			return
		case apdu := <-sf.sendRaw:
			sf.Debug("TX Raw[% x]", apdu)
			for wrCnt := 0; len(apdu) > wrCnt; {
				byteCount, err := sf.conn.Write(apdu[wrCnt:])
				if err != nil {
					// See: https://github.com/golang/go/issues/4373
					if err != io.EOF && err != io.ErrClosedPipe ||
						strings.Contains(err.Error(), "use of closed network connection") {
						sf.Error("sendRaw failed, %v", err)
						return
					}
					if e, ok := err.(net.Error); !ok || !e.Temporary() {
						sf.Error("sendRaw failed, %v", err)
						return
					}
					// temporary error may be recoverable
				}
				wrCnt += byteCount
			}
		}
	}
}

// run is the big fat state machine.
func (sf *SlaveSession) run(ctx context.Context) {
	sf.Debug("run started!")
	// before any thing make sure init
	sf.cleanUp()

	sf.ctx, sf.cancel = context.WithCancel(ctx)
	sf.setConnectStatus(protocol.StateConnected)
	sf.wg.Add(3)
	go sf.recvLoop()
	go sf.sendLoop()
	go sf.handlerLoop()

	// default: STOPDT, when protocol.StateConnected establish and not enable "data transfer" yet
	var isActive = false
	var checkTicker = time.NewTicker(protocol.TimeoutResolution)

	// transmission timestamps for timeout calculation
	var willNotTimeout = time.Now().Add(time.Hour * 24 * 365 * 100)

	var unAckRcvSince = willNotTimeout
	var idleTimeout3Sine = time.Now()         // 空闲间隔发起testFrAlive
	var testFrAliveSendSince = willNotTimeout // 当发起testFrAlive时,等待确认回复的超时间隔
	// 对于server端，无需对应的U-Frame 无需判断
	// var startDtActiveSendSince = willNotTimeout
	// var stopDtActiveSendSince = willNotTimeout

	sendSFrame := func(rcvSN uint16) {
		sf.Debug("TX sFrame %v", protocol.SAPCI{RcvSN: rcvSN})
		sf.sendRaw <- protocol.NewSFrame(rcvSN)
	}
	sendUFrame := func(which byte) {
		sf.Debug("TX uFrame %v", protocol.UAPCI{Function: which})
		sf.sendRaw <- protocol.NewUFrame(which)
	}

	sendIFrame := func(asdu1 []byte) {
		seqNo := sf.seqNoSend

		iframe, err := protocol.NewIFrame(seqNo, sf.seqNoRcv, asdu1)
		if err != nil {
			return
		}
		sf.ackNoRcv = sf.seqNoRcv
		sf.seqNoSend = (seqNo + 1) & 32767
		sf.pending = append(sf.pending, protocol.SeqPending{Seq: seqNo & 32767, SendTime: time.Now()})

		sf.Debug("TX iFrame %v", protocol.IAPCI{SendSN: seqNo, RcvSN: sf.seqNoRcv})
		sf.sendRaw <- iframe
	}
	if sf.onConnection != nil {
		sf.onConnection(sf)
	}
	defer func() {
		sf.setConnectStatus(protocol.StateDisconnected)
		checkTicker.Stop()
		_ = sf.conn.Close() // 连锁引发cancel
		sf.wg.Wait()
		if sf.connectionLost != nil {
			sf.connectionLost(sf)
		}
		sf.Debug("run stopped!")
	}()

	for {
		// IEC 60870-5-104 subclass 5.5: at most k I-frames may be
		// unacknowledged. Gate *before* sending so that after sendIFrame
		// the outstanding count never exceeds k.
		if isActive && protocol.SeqNoCount(sf.ackNoSend, sf.seqNoSend) < sf.config.SendUnAckLimitK {
			select {
			case o := <-sf.sendASDU:
				sendIFrame(o)
				idleTimeout3Sine = time.Now()
				continue
			case <-sf.ctx.Done():
				return
			default: // make no block
			}
		}
		select {
		case <-sf.ctx.Done():
			return
		case now := <-checkTicker.C:
			// check all timeouts
			if now.Sub(testFrAliveSendSince) >= sf.config.SendUnAckTimeout1 {
				// now.Sub(startDtActiveSendSince) >= t.SendUnAckTimeout1 ||
				// now.Sub(stopDtActiveSendSince) >= t.SendUnAckTimeout1 ||
				sf.Error("test frame alive confirm timeout t₁")
				return
			}
			// check oldest unacknowledged outbound
			if sf.ackNoSend != sf.seqNoSend &&
				//now.Sub(sf.peek()) >= sf.SendUnAckTimeout1 {
				now.Sub(sf.pending[0].SendTime) >= sf.config.SendUnAckTimeout1 {
				sf.ackNoSend++
				sf.Error("fatal transmission timeout t₁")
				return
			}

			// 确定最早发送的i-Frame是否超时,超时则回复sFrame
			if sf.ackNoRcv != sf.seqNoRcv &&
				(now.Sub(unAckRcvSince) >= sf.config.RecvUnAckTimeout2 ||
					now.Sub(idleTimeout3Sine) >= protocol.TimeoutResolution) {
				sendSFrame(sf.seqNoRcv)
				sf.ackNoRcv = sf.seqNoRcv
			}

			// 空闲时间到，发送TestFrActive帧,保活
			if now.Sub(idleTimeout3Sine) >= sf.config.IdleTimeout3 {
				sendUFrame(protocol.UTestFRActive)
				testFrAliveSendSince = time.Now()
				idleTimeout3Sine = testFrAliveSendSince
			}

		case frame := <-sf.rcvRaw:
			idleTimeout3Sine = time.Now() // 每收到一个i帧,S帧,U帧, 重置空闲定时器, t3
			apci, asduVal, err := protocol.ParseAPDU(frame.Data)
			if err != nil { // cannot happen with the recvLoop length guard, stay defensive
				sf.Warn("parse apdu failed, %v", err)
				protocol.ReleaseReceiveFrame(frame)
				continue
			}
			handedOff := false
			switch head := apci.(type) {
			case protocol.SAPCI:
				sf.Debug("RX sFrame %v", head)
				if !sf.updateAckNoOut(head.RcvSN) {
					sf.Error("fatal incoming acknowledge either earlier than previous or later than sendTime")
					protocol.ReleaseReceiveFrame(frame)
					return
				}

			case protocol.IAPCI:
				sf.Debug("RX iFrame %v", head)
				if !isActive {
					sf.Warn("station not active")
					break // not active, discard apdu
				}
				if !sf.updateAckNoOut(head.RcvSN) || head.SendSN != sf.seqNoRcv {
					sf.Error("fatal incoming acknowledge either earlier than previous or later than sendTime")
					protocol.ReleaseReceiveFrame(frame)
					return
				}

				handedOff = true
				sf.enqueueASDU(receivedASDU{raw: asduVal, frame: frame})
				if sf.ackNoRcv == sf.seqNoRcv { // first unacked
					unAckRcvSince = time.Now()
				}

				sf.seqNoRcv = (sf.seqNoRcv + 1) & 32767
				if protocol.SeqNoCount(sf.ackNoRcv, sf.seqNoRcv) >= sf.config.RecvUnAckLimitW {
					sendSFrame(sf.seqNoRcv)
					sf.ackNoRcv = sf.seqNoRcv
				}

			case protocol.UAPCI:
				sf.Debug("RX uFrame %v", head)
				switch head.Function {
				case protocol.UStartDTActive:
					sendUFrame(protocol.UStartDTConfirm)
					isActive = true
				// case protocol.UStartDTConfirm:
				// 	isActive = true
				// 	startDtActiveSendSince = willNotTimeout
				case protocol.UStopDTActive:
					sendUFrame(protocol.UStopDTConfirm)
					isActive = false
				// case protocol.UStopDTConfirm:
				// 	isActive = false
				// 	stopDtActiveSendSince = willNotTimeout
				case protocol.UTestFRActive:
					sendUFrame(protocol.UTestFRConfirm)
				case protocol.UTestFRConfirm:
					testFrAliveSendSince = willNotTimeout
				default:
					sf.Error("illegal U-Frame functions[0x%02x] ignored", head.Function)
				}
			}
			if !handedOff {
				protocol.ReleaseReceiveFrame(frame)
			}
		}
	}
}

// enqueueASDU hands a pooled frame to handlerLoop, or releases it on shutdown.
func (sf *SlaveSession) enqueueASDU(item receivedASDU) {
	select {
	case sf.rcvASDU <- item:
	case <-sf.ctx.Done():
		protocol.ReleaseReceiveFrame(item.frame)
	}
}

// handlerLoop handler iFrame asdu
func (sf *SlaveSession) handlerLoop() {
	sf.Debug("handlerLoop started")
	defer func() {
		sf.wg.Done()
		sf.Debug("handlerLoop stopped")
	}()

	for {
		select {
		case <-sf.ctx.Done():
			return
		case item := <-sf.rcvASDU:
			asduPack := asdu.NewEmptyASDU(sf.params)
			if err := asduPack.UnmarshalBinary(item.raw); err != nil {
				sf.Error("asdu UnmarshalBinary failed,%+v", err)
				protocol.ReleaseReceiveFrame(item.frame)
				continue
			}
			if err := sf.serverHandler(asduPack); err != nil {
				sf.Error("serverHandler falied,%+v", err)
			}
			protocol.ReleaseReceiveFrame(item.frame)
		}
	}
}

func (sf *SlaveSession) setConnectStatus(status uint32) {
	sf.rwMux.Lock()
	atomic.StoreUint32(&sf.status, status)
	sf.rwMux.Unlock()
}

func (sf *SlaveSession) connectStatus() uint32 {
	sf.rwMux.RLock()
	status := atomic.LoadUint32(&sf.status)
	sf.rwMux.RUnlock()
	return status
}

func (sf *SlaveSession) cleanUp() {
	sf.ackNoRcv = 0
	sf.ackNoSend = 0
	sf.seqNoRcv = 0
	sf.seqNoSend = 0
	sf.pending = nil
	// clear sending chan buffer
loop:
	for {
		select {
		case <-sf.sendRaw:
		case frame := <-sf.rcvRaw:
			protocol.ReleaseReceiveFrame(frame)
		case item := <-sf.rcvASDU:
			protocol.ReleaseReceiveFrame(item.frame)
		case <-sf.sendASDU:
		default:
			break loop
		}
	}
}

func (sf *SlaveSession) updateAckNoOut(ackNo uint16) (ok bool) {
	if ackNo == sf.ackNoSend {
		return true
	}
	// new acks validate， ack 不能在 req seq 前面,出错
	if protocol.SeqNoCount(sf.ackNoSend, sf.seqNoSend) < protocol.SeqNoCount(ackNo, sf.seqNoSend) {
		return false
	}

	// confirm reception; (ackNo-1)&32767 handles the sequence-number wrap
	// (ackNo == 0 acknowledges send sequence 32767).
	wanted := (ackNo - 1) & 32767
	found := false
	for i, v := range sf.pending {
		if v.Seq == wanted {
			sf.pending = sf.pending[i+1:]
			found = true
			break
		}
	}
	if !found {
		// ackNo is inside the sent window but the pending queue does not
		// contain it: internal inconsistency, treat as fatal.
		return false
	}

	sf.ackNoSend = ackNo
	return true
}

func (sf *SlaveSession) serverHandler(asduPack *asdu.ASDU) error {
	defer func() {
		if err := recover(); err != nil {
			sf.Critical("server handler %+v", err)
		}
	}()

	sf.Debug("ASDU %+v", asduPack)

	switch asduPack.Identifier.Type {
	case asdu.C_IC_NA_1: // InterrogationCmd
		if !(asduPack.Identifier.Coa.Cause == asdu.Activation ||
			asduPack.Identifier.Coa.Cause == asdu.Deactivation) {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}
		ioa, qoi := asduPack.GetInterrogationCmd()
		if ioa != asdu.InfoObjAddrIrrelevant {
			return asduPack.SendReplyMirror(sf, asdu.UnknownIOA)
		}
		return sf.handler.InterrogationHandler(sf, asduPack, qoi)

	case asdu.C_CI_NA_1: // CounterInterrogationCmd
		if asduPack.Identifier.Coa.Cause != asdu.Activation {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}
		ioa, qcc := asduPack.GetCounterInterrogationCmd()
		if ioa != asdu.InfoObjAddrIrrelevant {
			return asduPack.SendReplyMirror(sf, asdu.UnknownIOA)
		}
		return sf.handler.CounterInterrogationHandler(sf, asduPack, qcc)

	case asdu.C_RD_NA_1: // ReadCmd
		if asduPack.Identifier.Coa.Cause != asdu.Request {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}
		return sf.handler.ReadHandler(sf, asduPack, asduPack.GetReadCmd())

	case asdu.C_CS_NA_1: // ClockSynchronizationCmd
		if asduPack.Identifier.Coa.Cause != asdu.Activation {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}

		ioa, tm := asduPack.GetClockSynchronizationCmd()
		if ioa != asdu.InfoObjAddrIrrelevant {
			return asduPack.SendReplyMirror(sf, asdu.UnknownIOA)
		}
		return sf.handler.ClockSyncHandler(sf, asduPack, tm)

	case asdu.C_TS_NA_1: // TestCommand
		if asduPack.Identifier.Coa.Cause != asdu.Activation {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}
		ioa, _ := asduPack.GetTestCommand()
		if ioa != asdu.InfoObjAddrIrrelevant {
			return asduPack.SendReplyMirror(sf, asdu.UnknownIOA)
		}
		return asduPack.SendReplyMirror(sf, asdu.ActivationCon)

	case asdu.C_RP_NA_1: // ResetProcessCmd
		if asduPack.Identifier.Coa.Cause != asdu.Activation {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}
		ioa, qrp := asduPack.GetResetProcessCmd()
		if ioa != asdu.InfoObjAddrIrrelevant {
			return asduPack.SendReplyMirror(sf, asdu.UnknownIOA)
		}
		return sf.handler.ResetProcessHandler(sf, asduPack, qrp)
	case asdu.C_CD_NA_1: // DelayAcquireCommand
		if !(asduPack.Identifier.Coa.Cause == asdu.Activation ||
			asduPack.Identifier.Coa.Cause == asdu.Spontaneous) {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCOT)
		}
		if asduPack.CommonAddr == asdu.InvalidCommonAddr {
			return asduPack.SendReplyMirror(sf, asdu.UnknownCA)
		}
		ioa, msec := asduPack.GetDelayAcquireCommand()
		if ioa != asdu.InfoObjAddrIrrelevant {
			return asduPack.SendReplyMirror(sf, asdu.UnknownIOA)
		}
		return sf.handler.DelayAcquisitionHandler(sf, asduPack, msec)
	}

	if err := sf.handler.ASDUHandler(sf, asduPack); err != nil {
		return asduPack.SendReplyMirror(sf, asdu.UnknownTypeID)
	}
	return nil
}

// IsConnected get server session protocol.StateConnected state
func (sf *SlaveSession) IsConnected() bool {
	return sf.connectStatus() == protocol.StateConnected
}

// Params get params
func (sf *SlaveSession) Params() *asdu.Params {
	return sf.params
}

// Send asdu frame
func (sf *SlaveSession) Send(u *asdu.ASDU) error {
	if !sf.IsConnected() {
		return protocol.ErrUseClosedConnection
	}
	data, err := u.MarshalBinary()
	if err != nil {
		return err
	}
	select {
	case sf.sendASDU <- data:
	default:
		return protocol.ErrBufferFulled
	}
	return nil
}

// UnderlyingConn got under net.conn
func (sf *SlaveSession) UnderlyingConn() net.Conn {
	return sf.conn
}
