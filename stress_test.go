// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Stress tests for protocol-level operations: frame parsing, buffer pool,
// ASDU decode, sequence counters.
package iec104_test

import (
	"sync"
	"testing"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

func TestStressRapidFrameParse(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping stress test in short mode")
	}
	const frames = 50000
	for i := 0; i < frames; i++ {
		s := protocol.NewSFrame(uint16(i & 32767))
		if len(s) != 6 {
			t.Fatalf("bad s-frame len: %d", len(s))
		}
		apci, _, err := protocol.ParseAPDU(s)
		if err != nil {
			t.Fatalf("parse s-frame: %v", err)
		}
		if _, ok := apci.(protocol.SAPCI); !ok {
			t.Fatalf("not SAPCI: %T", apci)
		}
	}
}

func TestStressBufferPool(t *testing.T) {
	const workers = 16
	const rounds = 500
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				f := protocol.AcquireReceiveFrame()
				copy(f.Buffer[:6], []byte{0x68, 0x04, 0x01, 0x00, 0x02, 0x00})
				f.Data = f.Buffer[:6]
				protocol.ReleaseReceiveFrame(f)
			}
		}()
	}
	wg.Wait()
}

func TestStressSeqWrap(t *testing.T) {
	const frames = 100000
	for i := 0; i < frames; i++ {
		sn := uint16(i & 32767)
		rn := uint16((i + 1) & 32767)
		_, err := protocol.NewIFrame(sn, rn, []byte{0x01, 0x02})
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
	}
}

func TestStressPoolLimit(t *testing.T) {
	const rounds = 2000
	for i := 0; i < rounds; i++ {
		f1 := protocol.AcquireReceiveFrame()
		f2 := protocol.AcquireReceiveFrame()
		protocol.ReleaseReceiveFrame(f1)
		protocol.ReleaseReceiveFrame(f2)
	}
}

func TestStressConcurrentDecodeASDU(t *testing.T) {
	const workers = 8
	const rounds = 500
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				a := asdu.NewASDU(asdu.ParamsWide, asdu.Identifier{
					Type:       asdu.M_SP_NA_1,
					Variable:   asdu.VariableStruct{Number: 4},
					Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
					CommonAddr: 1,
				})
				for j := 0; j < 4; j++ {
					a.AppendInfoObjAddr(asdu.InfoObjAddr(j + 1))
					a.AppendBytes(0x01)
				}
				_ = a.GetSinglePoint()
			}
		}()
	}
	wg.Wait()
}
