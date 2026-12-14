// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package protocol

import "sync"

// ReceiveFrame is a reusable APDU receive buffer.
//
// The protocol receive loops used to allocate a full APDUSizeMax byte slice for
// every frame. High-rate spontaneous ASDU traffic therefore produced a steady
// stream of short-lived allocations. ReceiveFrame follows the buffer-pool
// convention used by the other edgeCore protocol libraries: acquire a frame
// from the pool, set Data to the valid APDU bytes, and release it once the
// ASDU has been decoded (asdu.ASDU.UnmarshalBinary copies the information
// objects, so the buffer is safe to reuse at that point).
//
// Buffer is the pooled backing array and must not be replaced by callers.
// Data is a slice of Buffer and must not outlive ReleaseReceiveFrame.
type ReceiveFrame struct {
	Buffer []byte
	Data   []byte
}

var receiveFramePool = sync.Pool{
	New: func() any {
		buf := make([]byte, APDUSizeMax)
		return &ReceiveFrame{Buffer: buf, Data: buf[:0]}
	},
}

// AcquireReceiveFrame takes an empty receive buffer from the pool.
func AcquireReceiveFrame() *ReceiveFrame {
	f := receiveFramePool.Get().(*ReceiveFrame)
	f.Data = f.Buffer[:0]
	return f
}

// ReleaseReceiveFrame returns a receive buffer to the pool. A nil frame is
// ignored so callers can defer the release unconditionally.
func ReleaseReceiveFrame(f *ReceiveFrame) {
	if f == nil {
		return
	}
	f.Data = f.Buffer[:0]
	receiveFramePool.Put(f)
}
