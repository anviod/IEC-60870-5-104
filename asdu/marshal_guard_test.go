// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Boundary tests for ASDU encode/decode: oversize payloads, zero VSQ count
// and trailing-byte rejection. These must return errors, never panic.
package asdu

import (
	"errors"
	"io"
	"testing"
)

func newSinglePointASDU(p *Params, number int) *ASDU {
	a := NewASDU(p, Identifier{
		Type:       M_SP_NA_1,
		Variable:   VariableStruct{Number: byte(number)},
		Coa:        CauseOfTransmission{Cause: Spontaneous},
		CommonAddr: 1,
	})
	for i := 0; i < number; i++ {
		_ = a.AppendInfoObjAddr(InfoObjAddr(i + 1))
		a.AppendBytes(0x01)
	}
	return a
}

// TestASDU_MarshalBinaryOversize ensures an over-long ASDU yields an error
// instead of panicking on the fixed bootstrap buffer (regression: previously
// `slice bounds out of range`).
func TestASDU_MarshalBinaryOversize(t *testing.T) {
	a := newSinglePointASDU(ParamsWide, 1)
	// force the information object beyond the 249-byte ASDU maximum
	a.infoObj = append(a.infoObj, make([]byte, ASDUSizeMax)...)

	_, err := a.MarshalBinary()
	if !errors.Is(err, ErrLengthOutOfRange) {
		t.Fatalf("expected ErrLengthOutOfRange, got: %v", err)
	}
}

// TestASDU_MarshalBinaryMaxSizeIsAccepted ensures exactly 249 bytes still
// encodes fine.
func TestASDU_MarshalBinaryMaxSizeIsAccepted(t *testing.T) {
	a := newSinglePointASDU(ParamsWide, 1)
	// fill up to exactly ASDUSizeMax: identifier size (wide) = 2+2+2 = 6
	remaining := ASDUSizeMax - a.IdentifierSize() - len(a.infoObj)
	a.AppendBytes(make([]byte, remaining)...)
	_, err := a.MarshalBinary()
	if err != nil {
		t.Fatalf("exact max-size ASDU should marshal, got: %v", err)
	}
}

// TestASDU_MarshalBinaryZeroVSQ ensures VSQ count 0 is rejected at the
// encoding entry point.
func TestASDU_MarshalBinaryZeroVSQ(t *testing.T) {
	a := NewASDU(ParamsWide, Identifier{
		Type:       M_SP_NA_1,
		Variable:   VariableStruct{Number: 0},
		Coa:        CauseOfTransmission{Cause: Spontaneous},
		CommonAddr: 1,
	})
	_, err := a.MarshalBinary()
	if !errors.Is(err, ErrNotAnyObjInfo) {
		t.Fatalf("expected ErrNotAnyObjInfo for VSQ 0, got: %v", err)
	}
}

// TestASDU_UnmarshalTrailingBytesRejected ensures extra trailing bytes beyond
// the VSQ-implied size produce an error instead of being silently truncated.
func TestASDU_UnmarshalTrailingBytesRejected(t *testing.T) {
	valid := newSinglePointASDU(ParamsWide, 2)
	raw, err := valid.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("exact size decodes", func(t *testing.T) {
		a := NewEmptyASDU(ParamsWide)
		if err := a.UnmarshalBinary(raw); err != nil {
			t.Fatalf("exact-size ASDU must decode: %v", err)
		}
	})

	t.Run("one trailing byte is rejected", func(t *testing.T) {
		padded := append(append([]byte{}, raw...), 0xAA)
		a := NewEmptyASDU(ParamsWide)
		err := a.UnmarshalBinary(padded)
		if !errors.Is(err, ErrLengthMismatch) {
			t.Fatalf("expected ErrLengthMismatch, got: %v", err)
		}
	})

	t.Run("truncated payload reports EOF", func(t *testing.T) {
		a := NewEmptyASDU(ParamsWide)
		if err := a.UnmarshalBinary(raw[:len(raw)-1]); !errors.Is(err, io.EOF) {
			t.Fatalf("expected io.EOF, got: %v", err)
		}
	})
}
