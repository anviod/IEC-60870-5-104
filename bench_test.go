// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Benchmark suite for the public API: APCI parse, ASDU decode and buffer pool.
package iec104_test

import (
	"testing"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// --- APCI encode ---

func BenchmarkNewIFrame(b *testing.B) {
	payload := make([]byte, 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = protocol.NewIFrame(uint16(i%32768), uint16(i%32768), payload)
	}
}

func BenchmarkNewSFrame(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = protocol.NewSFrame(uint16(i % 32768))
	}
}

func BenchmarkNewUFrame(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = protocol.NewUFrame(protocol.UStartDTActive)
	}
}

// --- APCI parse ---

func BenchmarkParseAPDU_I(b *testing.B) {
	data := []byte{0x68, 0x04, 0x02, 0x00, 0x04, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = protocol.ParseAPDU(data)
	}
}

func BenchmarkParseAPDU_S(b *testing.B) {
	data := []byte{0x68, 0x04, 0x01, 0x00, 0x02, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = protocol.ParseAPDU(data)
	}
}

func BenchmarkParseAPDU_U(b *testing.B) {
	data := []byte{0x68, 0x04, 0x07, 0x00, 0x00, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = protocol.ParseAPDU(data)
	}
}

// --- Buffer pool ---

func BenchmarkAcquireReleaseFrame(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f := protocol.AcquireReceiveFrame()
		protocol.ReleaseReceiveFrame(f)
	}
}

// --- ASDU decode ---

func BenchmarkDecodeASDU(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a := asdu.NewASDU(asdu.ParamsWide, asdu.Identifier{
			Type:       asdu.M_SP_NA_1,
			Variable:   asdu.VariableStruct{Number: 10},
			Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
			CommonAddr: 1,
		})
		for j := uint32(1); j <= 10; j++ {
			a.AppendInfoObjAddr(asdu.InfoObjAddr(j))
			a.AppendBytes(0x01)
		}
		// Exercise GetSinglePoint which walks info objects
		_ = a.GetSinglePoint()
	}
}
