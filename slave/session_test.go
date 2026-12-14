// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package slave

import (
	"errors"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// White-box tests for the session outbound acknowledge bookkeeping
// (updateAckNoOut), mirroring the master-side cases.

func TestSessionUpdateAckNoOut_SequenceWrap(t *testing.T) {
	s := &SlaveSession{}
	s.ackNoSend, s.seqNoSend = 32767, 0
	s.pending = []protocol.SeqPending{{Seq: 32767}}

	if ok := s.updateAckNoOut(0); !ok {
		t.Fatal("ack 0 (acking seq 32767 across wrap) should be accepted")
	}
	if s.ackNoSend != 0 || len(s.pending) != 0 {
		t.Fatalf("ackNoSend=%d pending=%v, want 0 and empty", s.ackNoSend, s.pending)
	}
}

func TestSessionUpdateAckNoOut_MissingPendingIsFatal(t *testing.T) {
	s := &SlaveSession{}
	s.ackNoSend, s.seqNoSend = 3, 5
	s.pending = []protocol.SeqPending{{Seq: 5}}

	if ok := s.updateAckNoOut(4); ok {
		t.Fatal("ack for a sequence missing from pending must be rejected")
	}
}

// TestSlaveSendPartialFailure verifies the broadcast delivery semantics: with
// no sessions it succeeds; when any session rejects the ASDU the caller gets
// an error wrapping ErrBroadcastPartial with failed/total counts.
func TestSlaveSendPartialFailure(t *testing.T) {
	srv := NewSlave(NoopHandler{})

	// no sessions: nothing to deliver, success
	a := asdu.NewASDU(&srv.params, asdu.Identifier{
		Type:       asdu.M_SP_NA_1,
		Variable:   asdu.VariableStruct{Number: 1},
		Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
		CommonAddr: 1,
	})
	if err := srv.Send(a); err != nil {
		t.Fatalf("broadcast without sessions should succeed, got: %v", err)
	}

	// one session with a full queue -> partial failure
	full := &SlaveSession{sendASDU: make(chan []byte, 1)}
	full.sendASDU <- []byte{} // occupy the only slot
	full.setConnectStatus(protocol.StateConnected)

	srv.mux.Lock()
	srv.sessions[full] = struct{}{}
	srv.mux.Unlock()

	err := srv.Send(a)
	if !errors.Is(err, ErrBroadcastPartial) {
		t.Fatalf("expected ErrBroadcastPartial, got: %v", err)
	}

	// drain the queue: next broadcast succeeds again
	<-full.sendASDU
	if err := srv.Send(a); err != nil {
		t.Fatalf("broadcast after draining should succeed, got: %v", err)
	}
}

// TestSlaveSetConfigInvalidSurfacesAtStart verifies an invalid config is not
// silently replaced by defaults but reported by Start.
func TestSlaveSetConfigInvalidSurfacesAtStart(t *testing.T) {
	srv := NewSlave(NoopHandler{})
	srv.SetConfig(protocol.Config{
		ConnectTimeout0:   5 * time.Second,
		SendUnAckLimitK:   12,
		SendUnAckTimeout1: 15 * time.Second,
		RecvUnAckLimitW:   12, // violates w <= 2/3 k
		RecvUnAckTimeout2: 10 * time.Second,
		IdleTimeout3:      20 * time.Second,
	})
	if err := srv.Start("127.0.0.1:0"); err == nil {
		t.Fatal("Start must fail with an invalid config")
	}
	// a valid config clears the error
	srv.SetConfig(protocol.DefaultConfig())
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start after valid config should succeed: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}
