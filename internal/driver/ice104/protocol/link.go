package protocol

import "time"

// TimeoutResolution is the internal tick used to check t1/t2/t3 deadlines.
// The companion standard defines t1/t2/t3 in seconds; a 100ms tick keeps the
// state machine responsive without generating meaningful extra traffic.
const TimeoutResolution = 100 * time.Millisecond

// Connection states shared by master and slave state machines.
const (
	StateInitial uint32 = iota
	StateDisconnected
	StateConnected
)

// SeqNoCount returns the number of outstanding I-frames between two mod-32768
// sequence numbers. It is the canonical wrap-around helper for k/w accounting.
func SeqNoCount(nextAckNo, nextSeqNo uint16) uint16 {
	if nextAckNo > nextSeqNo {
		nextSeqNo += 32768
	}
	return nextSeqNo - nextAckNo
}
