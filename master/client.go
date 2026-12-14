// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package master

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	log "github.com/anviod/IEC-60870-5-104/helpers/log"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

const (
	inactive = iota
	active
)

// receivedASDU couples a decoded ASDU byte slice with the pooled receive
// buffer that backs it. The buffer is released by handlerLoop after
// asdu.ASDU.UnmarshalBinary has copied the information objects.
type receivedASDU struct {
	raw   []byte
	frame *protocol.ReceiveFrame
}

// Master is an IEC104 master
type Master struct {
	option  Option
	conn    net.Conn
	handler Handler

	// channel
	rcvASDU  chan receivedASDU           // for received asdu
	sendASDU chan []byte                 // for send asdu
	rcvRaw   chan *protocol.ReceiveFrame // for recvLoop raw master frame
	sendRaw  chan []byte                 // for sendLoop raw master frame

	// I帧的发送与接收序号
	seqNoSend uint16 // sequence number of next outbound I-frame
	ackNoSend uint16 // outbound sequence number yet to be confirmed
	seqNoRcv  uint16 // sequence number of next inbound I-frame
	ackNoRcv  uint16 // inbound sequence number yet to be confirmed

	// maps sendTime I-frames to their respective sequence number
	pending []protocol.SeqPending

	startDtActiveSendSince atomic.Value // 当发送startDtActive时,等待确认回复的超时间隔
	stopDtActiveSendSince  atomic.Value // 当发起stopDtActive时,等待确认回复的超时

	// 连接状态
	status   uint32
	rwMux    sync.RWMutex
	isActive uint32

	// 其他
	log.Logger

	wg          sync.WaitGroup
	ctx         context.Context
	cancel      context.CancelFunc
	closeCancel context.CancelFunc
	closeDone   chan struct{} // closed when the dial loop has fully exited

	onConnect        func(c *Master)
	onConnectionLost func(c *Master)
}

// NewMaster returns an IEC104 master,default config and default asdu.ParamsWide params
func NewMaster(handler Handler, o *Option) *Master {
	return &Master{
		option:           *o,
		handler:          handler,
		rcvASDU:          make(chan receivedASDU, protocol.ChannelCapacity(o.config.RecvUnAckLimitW, 4)),
		sendASDU:         make(chan []byte, protocol.ChannelCapacity(o.config.SendUnAckLimitK, 4)),
		rcvRaw:           make(chan *protocol.ReceiveFrame, protocol.ChannelCapacity(o.config.RecvUnAckLimitW, 5)),
		sendRaw:          make(chan []byte, protocol.ChannelCapacity(o.config.SendUnAckLimitK, 5)), // may not block!
		Logger:           log.NewLogger("master client => "),
		onConnect:        func(*Master) {},
		onConnectionLost: func(*Master) {},
	}
}

// SetOnConnectHandler set on connect handler
func (sf *Master) SetOnConnectHandler(f func(c *Master)) *Master {
	if f != nil {
		sf.onConnect = f
	}
	return sf
}

// SetConnectionLostHandler set connection lost handler
func (sf *Master) SetConnectionLostHandler(f func(c *Master)) *Master {
	if f != nil {
		sf.onConnectionLost = f
	}
	return sf
}

// Start start the server,and return quickly,if it nil,the server will protocol.StateDisconnected background,other failed
func (sf *Master) Start() error {
	return sf.StartContext(context.Background())
}

// StartContext starts the master in the background. Cancelling ctx stops the
// master and prevents further reconnect attempts. It returns an error
// immediately if a previous SetConfig was invalid (no silent defaults).
func (sf *Master) StartContext(ctx context.Context) error {
	if sf.option.server == nil {
		return errors.New("empty remote server")
	}
	if ctx == nil {
		return errors.New("nil context")
	}
	if sf.option.configErr != nil {
		return sf.option.configErr
	}
	if sf.option.paramsErr != nil {
		return sf.option.paramsErr
	}

	go sf.running(ctx)
	return nil
}

// Connect is
func (sf *Master) running(parent context.Context) {
	var ctx context.Context
	var done chan struct{}

	sf.rwMux.Lock()
	if !atomic.CompareAndSwapUint32(&sf.status, protocol.StateInitial, protocol.StateDisconnected) {
		sf.rwMux.Unlock()
		return
	}
	ctx, sf.closeCancel = context.WithCancel(parent)
	done = make(chan struct{})
	sf.closeDone = done
	sf.rwMux.Unlock()
	defer func() {
		sf.setConnectStatus(protocol.StateInitial)
		close(done)
	}()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		sf.Debug("connecting server %+v", sf.option.server)
		conn, err := protocol.OpenConnection(sf.option.server, sf.option.TLSConfig, sf.option.config.ConnectTimeout0)
		if err != nil {
			sf.Error("connect failed, %v", err)
			if !sf.option.autoReconnect {
				return
			}
			// cancellable reconnect backoff so Close() is prompt
			timer := time.NewTimer(sf.option.reconnectInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		sf.Debug("connect success")
		sf.conn = conn
		sf.run(ctx)

		sf.Debug("protocol.StateDisconnected server %+v", sf.option.server)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Millisecond * time.Duration(500+rand.Intn(500))):
			// 随机500ms-1s的重试，避免快速重试造成服务器许多无效连接
		}
	}
}

func (sf *Master) recvLoop() {
	sf.Debug("recvLoop started")
	defer func() {
		sf.cancel()
		sf.wg.Done()
		sf.Debug("recvLoop stopped")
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
				if rdCnt == 0 && err == io.EOF {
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

func (sf *Master) sendLoop() {
	sf.Debug("sendLoop started")
	defer func() {
		sf.cancel()
		sf.wg.Done()
		sf.Debug("sendLoop stopped")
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
func (sf *Master) run(ctx context.Context) {
	sf.Debug("run started!")
	// before any thing make sure init
	sf.cleanUp()

	sf.ctx, sf.cancel = context.WithCancel(ctx)
	sf.setConnectStatus(protocol.StateConnected)
	sf.wg.Add(3)
	go sf.recvLoop()
	go sf.sendLoop()
	go sf.handlerLoop()

	var checkTicker = time.NewTicker(protocol.TimeoutResolution)

	// transmission timestamps for timeout calculation
	var willNotTimeout = time.Now().Add(time.Hour * 24 * 365 * 100)

	var unAckRcvSince = willNotTimeout
	var idleTimeout3Sine = time.Now()         // 空闲间隔发起testFrAlive
	var testFrAliveSendSince = willNotTimeout // 当发起testFrAlive时,等待确认回复的超时间隔

	sf.startDtActiveSendSince.Store(willNotTimeout)
	sf.stopDtActiveSendSince.Store(willNotTimeout)

	sendSFrame := func(rcvSN uint16) {
		sf.Debug("TX sFrame %v", protocol.SAPCI{RcvSN: rcvSN})
		sf.sendRaw <- protocol.NewSFrame(rcvSN)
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

	defer func() {
		// default: STOPDT, when protocol.StateConnected establish and not enable "data transfer" yet
		atomic.StoreUint32(&sf.isActive, inactive)
		sf.setConnectStatus(protocol.StateDisconnected)
		checkTicker.Stop()
		_ = sf.conn.Close() // 连锁引发cancel
		sf.wg.Wait()
		sf.onConnectionLost(sf)
		sf.Debug("run stopped!")
	}()

	sf.onConnect(sf)
	for {
		// IEC 60870-5-104 subclass 5.5: at most k I-frames may be
		// unacknowledged. Gate *before* sending so that after sendIFrame
		// the outstanding count never exceeds k.
		if atomic.LoadUint32(&sf.isActive) == active && protocol.SeqNoCount(sf.ackNoSend, sf.seqNoSend) < sf.option.config.SendUnAckLimitK {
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
			if now.Sub(testFrAliveSendSince) >= sf.option.config.SendUnAckTimeout1 ||
				now.Sub(sf.startDtActiveSendSince.Load().(time.Time)) >= sf.option.config.SendUnAckTimeout1 ||
				now.Sub(sf.stopDtActiveSendSince.Load().(time.Time)) >= sf.option.config.SendUnAckTimeout1 {
				sf.Error("test frame alive confirm timeout t₁")
				return
			}
			// check oldest unacknowledged outbound
			if sf.ackNoSend != sf.seqNoSend &&
				//now.Sub(sf.peek()) >= sf.SendUnAckTimeout1 {
				now.Sub(sf.pending[0].SendTime) >= sf.option.config.SendUnAckTimeout1 {
				sf.ackNoSend++
				sf.Error("fatal transmission timeout t₁")
				return
			}

			// 确定最早发送的i-Frame是否超时,超时则回复sFrame
			if sf.ackNoRcv != sf.seqNoRcv &&
				(now.Sub(unAckRcvSince) >= sf.option.config.RecvUnAckTimeout2 ||
					now.Sub(idleTimeout3Sine) >= protocol.TimeoutResolution) {
				sendSFrame(sf.seqNoRcv)
				sf.ackNoRcv = sf.seqNoRcv
			}

			// 空闲时间到，发送TestFrActive帧,保活
			if now.Sub(idleTimeout3Sine) >= sf.option.config.IdleTimeout3 {
				sf.sendUFrame(protocol.UTestFRActive)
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
				if atomic.LoadUint32(&sf.isActive) == inactive {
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
				if protocol.SeqNoCount(sf.ackNoRcv, sf.seqNoRcv) >= sf.option.config.RecvUnAckLimitW {
					sendSFrame(sf.seqNoRcv)
					sf.ackNoRcv = sf.seqNoRcv
				}

			case protocol.UAPCI:
				sf.Debug("RX uFrame %v", head)
				switch head.Function {
				//case protocol.UStartDTActive:
				//	sf.sendUFrame(protocol.UStartDTConfirm)
				//	atomic.StoreUint32(&sf.isActive, active)
				case protocol.UStartDTConfirm:
					atomic.StoreUint32(&sf.isActive, active)
					sf.startDtActiveSendSince.Store(willNotTimeout)
				//case protocol.UStopDTActive:
				//	sf.sendUFrame(protocol.UStopDTConfirm)
				//	atomic.StoreUint32(&sf.isActive, inactive)
				case protocol.UStopDTConfirm:
					atomic.StoreUint32(&sf.isActive, inactive)
					sf.stopDtActiveSendSince.Store(willNotTimeout)
				case protocol.UTestFRActive:
					sf.sendUFrame(protocol.UTestFRConfirm)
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

// enqueueASDU hands a pooled frame to handlerLoop. If the link is already
// shutting down the frame is returned to the pool instead of being leaked.
func (sf *Master) enqueueASDU(item receivedASDU) {
	select {
	case sf.rcvASDU <- item:
	case <-sf.ctx.Done():
		protocol.ReleaseReceiveFrame(item.frame)
	}
}

func (sf *Master) handlerLoop() {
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
			asduPack := asdu.NewEmptyASDU(&sf.option.params)
			if err := asduPack.UnmarshalBinary(item.raw); err != nil {
				sf.Warn("asdu UnmarshalBinary failed,%+v", err)
				protocol.ReleaseReceiveFrame(item.frame)
				continue
			}
			if err := sf.clientHandler(asduPack); err != nil {
				sf.Warn("Falied handling I frame, error: %v", err)
			}
			protocol.ReleaseReceiveFrame(item.frame)
		}
	}
}

func (sf *Master) setConnectStatus(status uint32) {
	sf.rwMux.Lock()
	atomic.StoreUint32(&sf.status, status)
	sf.rwMux.Unlock()
}

func (sf *Master) connectStatus() uint32 {
	sf.rwMux.RLock()
	status := atomic.LoadUint32(&sf.status)
	sf.rwMux.RUnlock()
	return status
}

func (sf *Master) cleanUp() {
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

func (sf *Master) sendUFrame(which byte) {
	sf.Debug("TX uFrame %v", protocol.UAPCI{Function: which})
	sf.sendRaw <- protocol.NewUFrame(which)
}

func (sf *Master) updateAckNoOut(ackNo uint16) (ok bool) {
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

// IsConnected get server session protocol.StateConnected state
func (sf *Master) IsConnected() bool {
	return sf.connectStatus() == protocol.StateConnected
}

// clientHandler hand response handler
func (sf *Master) clientHandler(asduPack *asdu.ASDU) error {
	defer func() {
		if err := recover(); err != nil {
			sf.Critical("client handler %+v", err)
		}
	}()

	sf.Debug("ASDU %+v", asduPack)

	switch asduPack.Identifier.Type {
	case asdu.C_IC_NA_1: // InterrogationCmd
		return sf.handler.InterrogationHandler(sf, asduPack)

	case asdu.C_CI_NA_1: // CounterInterrogationCmd
		return sf.handler.CounterInterrogationHandler(sf, asduPack)

	case asdu.C_RD_NA_1: // ReadCmd
		return sf.handler.ReadHandler(sf, asduPack)

	case asdu.C_CS_NA_1: // ClockSynchronizationCmd
		return sf.handler.ClockSyncHandler(sf, asduPack)

	case asdu.C_TS_NA_1: // TestCommand
		return sf.handler.TestCommandHandler(sf, asduPack)

	case asdu.C_RP_NA_1: // ResetProcessCmd
		return sf.handler.ResetProcessHandler(sf, asduPack)

	case asdu.C_CD_NA_1: // DelayAcquireCommand
		return sf.handler.DelayAcquisitionHandler(sf, asduPack)
	}

	return sf.handler.ASDUHandler(sf, asduPack)
}

// Params returns params of client
func (sf *Master) Params() *asdu.Params {
	return &sf.option.params
}

// Send send asdu
func (sf *Master) Send(a *asdu.ASDU) error {
	if !sf.IsConnected() {
		return protocol.ErrUseClosedConnection
	}
	if atomic.LoadUint32(&sf.isActive) == inactive {
		return protocol.ErrNotActive
	}
	data, err := a.MarshalBinary()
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

// UnderlyingConn returns underlying conn of client
func (sf *Master) UnderlyingConn() net.Conn {
	return sf.conn
}

// Close cancels the dial loop and waits until it has fully exited (including
// any active session teardown). It is safe to call repeatedly. Do not call
// Close from inside the connection callbacks (onConnect/onConnectionLost) —
// that would deadlock.
func (sf *Master) Close() error {
	sf.rwMux.Lock()
	if sf.closeCancel != nil {
		sf.closeCancel()
	}
	done := sf.closeDone
	sf.rwMux.Unlock()
	if done != nil {
		<-done
	}
	return nil
}

// SendStartDt start data transmission on this connection
func (sf *Master) SendStartDt() {
	sf.startDtActiveSendSince.Store(time.Now())
	sf.sendUFrame(protocol.UStartDTActive)
}

// SendStopDt stop data transmission on this connection
func (sf *Master) SendStopDt() {
	sf.stopDtActiveSendSince.Store(time.Now())
	sf.sendUFrame(protocol.UStopDTActive)
}

// InterrogationCmd wrap asdu.InterrogationCmd
func (sf *Master) InterrogationCmd(coa asdu.CauseOfTransmission, ca asdu.CommonAddr, qoi asdu.QualifierOfInterrogation) error {
	return asdu.InterrogationCmd(sf, coa, ca, qoi)
}

// CounterInterrogationCmd wrap asdu.CounterInterrogationCmd
func (sf *Master) CounterInterrogationCmd(coa asdu.CauseOfTransmission, ca asdu.CommonAddr, qcc asdu.QualifierCountCall) error {
	return asdu.CounterInterrogationCmd(sf, coa, ca, qcc)
}

// ReadCmd wrap asdu.ReadCmd
func (sf *Master) ReadCmd(coa asdu.CauseOfTransmission, ca asdu.CommonAddr, ioa asdu.InfoObjAddr) error {
	return asdu.ReadCmd(sf, coa, ca, ioa)
}

// ClockSynchronizationCmd wrap asdu.ClockSynchronizationCmd
func (sf *Master) ClockSynchronizationCmd(coa asdu.CauseOfTransmission, ca asdu.CommonAddr, t time.Time) error {
	return asdu.ClockSynchronizationCmd(sf, coa, ca, t)
}

// ResetProcessCmd wrap asdu.ResetProcessCmd
func (sf *Master) ResetProcessCmd(coa asdu.CauseOfTransmission, ca asdu.CommonAddr, qrp asdu.QualifierOfResetProcessCmd) error {
	return asdu.ResetProcessCmd(sf, coa, ca, qrp)
}

// DelayAcquireCommand wrap asdu.DelayAcquireCommand
func (sf *Master) DelayAcquireCommand(coa asdu.CauseOfTransmission, ca asdu.CommonAddr, msec uint16) error {
	return asdu.DelayAcquireCommand(sf, coa, ca, msec)
}

// TestCommand  wrap asdu.TestCommand
func (sf *Master) TestCommand(coa asdu.CauseOfTransmission, ca asdu.CommonAddr) error {
	return asdu.TestCommand(sf, coa, ca)
}
