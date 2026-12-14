// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Window-boundary integration test: a transparent TCP proxy between master
// and slave records every I-frame/S-frame on the wire and asserts the IEC
// 60870-5-104 invariant "at most k unacknowledged I-frames in flight".
//
// The proxy delays the slave->master direction so a k+1 violation would be
// observable before any acknowledgement arrives.
package iec104_test

import (
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/master"
	"github.com/anviod/IEC-60870-5-104/protocol"
	"github.com/anviod/IEC-60870-5-104/slave"
)

// wireNoop answers nothing; the slave still S-acknowledges I-frames at w=1.
type wireNoop struct{ slave.NoopHandler }

// readAPDU reads one complete APDU (start 0x68, length byte, payload).
func readAPDU(r io.Reader) ([]byte, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	if head[0] != protocol.StartFrame {
		return nil, io.ErrUnexpectedEOF
	}
	body := make([]byte, int(head[1]))
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return append(head, body...), nil
}

type windowWatcher struct {
	mu          sync.Mutex
	k           int
	outstanding map[uint16]struct{}
	seen        map[uint16]bool
	violations  int
}

func (w *windowWatcher) onMasterIFrame(sn uint16) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.outstanding) >= w.k {
		w.violations++
	}
	w.outstanding[sn] = struct{}{}
	w.seen[sn] = true
}

func (w *windowWatcher) onSlaveSFrame(rcvSN uint16) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for sn := range w.outstanding {
		if sn < rcvSN { // no sequence wrap within this test's range
			delete(w.outstanding, sn)
		}
	}
}

func (w *windowWatcher) snapshot() (violations, seen int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.violations, len(w.seen)
}

// pumpMasterToSlave forwards frames master->slave and tracks I-frame SNs.
func pumpMasterToSlave(src, dst net.Conn, w *windowWatcher) error {
	for {
		frame, err := readAPDU(src)
		if err != nil {
			return err
		}
		if len(frame) >= 6 && frame[2]&0x01 == 0 { // I-frame
			sn := uint16(frame[2])>>1 | uint16(frame[3])<<7
			w.onMasterIFrame(sn)
		}
		if _, err := dst.Write(frame); err != nil {
			return err
		}
	}
}

// pumpSlaveToMaster forwards frames slave->master with a small delay so a
// window violation has time to manifest on the wire.
func pumpSlaveToMaster(src, dst net.Conn, w *windowWatcher, delay time.Duration) error {
	for {
		frame, err := readAPDU(src)
		if err != nil {
			return err
		}
		if len(frame) >= 6 && frame[2]&0x03 == 0x01 { // S-frame
			rcvSN := uint16(frame[4])>>1 | uint16(frame[5])<<7
			w.onSlaveSFrame(rcvSN)
		}
		time.Sleep(delay)
		if _, err := dst.Write(frame); err != nil {
			return err
		}
	}
}

// TestSendWindowNeverExceedsK drives k=1 traffic through a proxy and asserts
// that no more than k unacknowledged I-frames appear on the wire.
func TestSendWindowNeverExceedsK(t *testing.T) {
	const totalFrames = 6

	// real slave behind the proxy: w=1 so it S-acknowledges every I-frame
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := slave.NewSlave(wireNoop{}).
		SetConfig(protocol.Config{
			ConnectTimeout0:   5 * time.Second,
			SendUnAckTimeout1: 5 * time.Second,
			RecvUnAckTimeout2: 3 * time.Second,
			RecvUnAckLimitW:   1,
		})
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(ln)
	}()
	defer func() {
		_ = srv.Close()
		<-srvDone
	}()

	// transparent proxy with a delayed return path
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	watcher := &windowWatcher{
		k:           1,
		outstanding: make(map[uint16]struct{}),
		seen:        make(map[uint16]bool),
	}
	proxyDone := make(chan struct{})
	go func() {
		defer close(proxyDone)
		for {
			mconn, err := proxy.Accept()
			if err != nil {
				return
			}
			sconn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				_ = mconn.Close()
				return
			}
			go func() { _ = pumpMasterToSlave(mconn, sconn, watcher) }()
			go func() { _ = pumpSlaveToMaster(sconn, mconn, watcher, 30*time.Millisecond) }()
		}
	}()
	defer func() {
		_ = proxy.Close()
		<-proxyDone
	}()

	host, portStr, _ := net.SplitHostPort(proxy.Addr().String())
	opt := master.NewOption().
		SetAutoReconnect(false).
		SetConfig(protocol.Config{
			ConnectTimeout0:   5 * time.Second,
			SendUnAckLimitK:   1,
			RecvUnAckLimitW:   1,
			SendUnAckTimeout1: 5 * time.Second,
			RecvUnAckTimeout2: 3 * time.Second,
			IdleTimeout3:      20 * time.Second,
		})
	if err := opt.AddRemoteServer("tcp://" + host + ":" + portStr); err != nil {
		t.Fatal(err)
	}
	m := master.NewMaster(&masterNoop{}, opt)
	m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	// wait for STARTDT confirm, then push 6 monitor ASDUs as fast as the
	// window allows
	go func() {
		deadline := time.Now().Add(6 * time.Second)
		for !m.IsActive() {
			if time.Now().After(deadline) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		for sent := 0; sent < totalFrames && time.Now().Before(deadline); {
			a := asdu.NewASDU(m.Params(), asdu.Identifier{
				Type:       asdu.M_SP_NA_1,
				Variable:   asdu.VariableStruct{Number: 1},
				Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
				CommonAddr: 1,
			})
			_ = a.AppendInfoObjAddr(1)
			a.AppendBytes(0x01)
			if err := m.Send(a); err != nil {
				if err == protocol.ErrNotActive || err == protocol.ErrBufferFulled {
					time.Sleep(5 * time.Millisecond)
					continue
				}
				return // connection gone
			}
			sent++
		}
	}()

	// wait until all 6 I-frames have been observed on the wire
	deadline := time.Now().Add(8 * time.Second)
	for {
		_, seen := watcher.snapshot()
		if seen >= totalFrames {
			break
		}
		if time.Now().After(deadline) {
			violations, seen := watcher.snapshot()
			t.Fatalf("timeout: only %d/%d frames observed, violations=%d", seen, totalFrames, violations)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// give the last ack a moment, then check the invariant
	time.Sleep(100 * time.Millisecond)
	violations, seen := watcher.snapshot()
	if violations > 0 {
		t.Fatalf("IEC 60870-5-104 window violated: %d k+1 transmissions detected (k=1, seen=%d)", violations, seen)
	}
	if seen < totalFrames {
		t.Fatalf("expected %d frames, saw %d", totalFrames, seen)
	}
}
