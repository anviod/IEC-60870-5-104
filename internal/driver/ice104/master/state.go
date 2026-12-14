package master

import (
	"sync/atomic"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
)

// IsActive reports whether STARTDT has been confirmed and I-frames may be sent.
func (sf *Master) IsActive() bool {
	return atomic.LoadUint32(&sf.isActive) == active
}

// IsClosed reports whether the dial loop has been stopped.
func (sf *Master) IsClosed() bool {
	return sf.connectStatus() == protocol.StateInitial
}
