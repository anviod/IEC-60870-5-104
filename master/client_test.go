// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package master

import (
	"testing"

	"github.com/anviod/IEC-60870-5-104/protocol"
)

// White-box tests for the outbound acknowledge bookkeeping (updateAckNoOut),
// with focus on sequence-number wrap and inconsistent-ack detection.

func TestUpdateAckNoOut_AckInOrder(t *testing.T) {
	m := &Master{}
	m.ackNoSend, m.seqNoSend = 0, 3
	m.pending = []protocol.SeqPending{{Seq: 0}, {Seq: 1}, {Seq: 2}}

	if ok := m.updateAckNoOut(2); !ok {
		t.Fatal("expected ack 2 to be accepted")
	}
	if m.ackNoSend != 2 {
		t.Fatalf("ackNoSend = %d, want 2", m.ackNoSend)
	}
	if len(m.pending) != 1 || m.pending[0].Seq != 2 {
		t.Fatalf("pending = %v, want [{2}]", m.pending)
	}
}

func TestUpdateAckNoOut_SequenceWrap(t *testing.T) {
	m := &Master{}
	// send sequence 32767 was the last frame, seqNoSend wrapped to 0;
	// the peer acknowledges with RcvSN == 0.
	m.ackNoSend, m.seqNoSend = 32767, 0
	m.pending = []protocol.SeqPending{{Seq: 32767}}

	if ok := m.updateAckNoOut(0); !ok {
		t.Fatal("ack 0 (acking seq 32767 across wrap) should be accepted")
	}
	if m.ackNoSend != 0 {
		t.Fatalf("ackNoSend = %d, want 0", m.ackNoSend)
	}
	if len(m.pending) != 0 {
		t.Fatalf("pending = %v, want empty", m.pending)
	}
}

func TestUpdateAckNoOut_StaleAck(t *testing.T) {
	m := &Master{}
	m.ackNoSend, m.seqNoSend = 2, 4
	m.pending = []protocol.SeqPending{{Seq: 2}, {Seq: 3}}

	if ok := m.updateAckNoOut(2); !ok {
		t.Fatal("repeated (stale) ack should be a no-op success")
	}
	if len(m.pending) != 2 {
		t.Fatalf("stale ack must not drop pending frames: %v", m.pending)
	}
}

func TestUpdateAckNoOut_AckBeyondWindow(t *testing.T) {
	m := &Master{}
	m.ackNoSend, m.seqNoSend = 0, 2
	m.pending = []protocol.SeqPending{{Seq: 0}, {Seq: 1}}

	// ack 5 is ahead of everything sent (only 0..1 outstanding)
	if ok := m.updateAckNoOut(5); ok {
		t.Fatal("ack beyond the sent window must be rejected")
	}
}

func TestUpdateAckNoOut_MissingPendingIsFatal(t *testing.T) {
	m := &Master{}
	// internal inconsistency: ackNoSend=3, seqNoSend=5 but pending only
	// contains seq 5 (3 and 4 are missing).
	m.ackNoSend, m.seqNoSend = 3, 5
	m.pending = []protocol.SeqPending{{Seq: 5}}

	if ok := m.updateAckNoOut(4); ok {
		t.Fatal("ack for a sequence missing from pending must be rejected")
	}
	if m.ackNoSend != 3 {
		t.Fatalf("rejected ack must not advance ackNoSend: %d", m.ackNoSend)
	}
}

func TestSendWindowGate_Config(t *testing.T) {
	// Sanity: the run loop gates sending with "< k" so the outstanding count
	// never exceeds k. Verify the constants through ChannelCapacity to guard
	// the related buffer math against uint16 wrap regressions.
	if got := protocol.ChannelCapacity(4096, 4); got != 4096 {
		t.Fatalf("uint16 wrap regression: ChannelCapacity(4096,4) = %d", got)
	}
	if got := protocol.ChannelCapacity(32767, 5); got != protocol.MaxChannelCapacity {
		t.Fatalf("expected clamp to %d, got %d", protocol.MaxChannelCapacity, got)
	}
}
