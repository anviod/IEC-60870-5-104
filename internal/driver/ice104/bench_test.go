package ice104

import (
	"context"
	"strconv"
	"testing"

	"github.com/anviod/IEC-60870-5-104/internal/driver"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

// --- APCI encode/decode ---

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

func BenchmarkParseAPDU_I(b *testing.B) {
	data := []byte{0x68, 0x04, 0x02, 0x00, 0x04, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = protocol.ParseAPDU(data)
	}
}

func BenchmarkParseAPDU_S(b *testing.B) {
	data := []byte{0x68, 0x04, 0x01, 0x00, 0x02, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = protocol.ParseAPDU(data)
	}
}

func BenchmarkParseAPDU_U(b *testing.B) {
	data := []byte{0x68, 0x04, 0x07, 0x00, 0x00, 0x00}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = protocol.ParseAPDU(data)
	}
}

// --- Config ---

func BenchmarkParseDeviceConfig(b *testing.B) {
	raw := map[string]any{
		"ip":            "192.168.1.10",
		"port":          2405,
		"commonAddress": 2,
		"t0":            5,
		"t1":            6,
		"k":             20,
		"w":             12,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = parseDeviceConfig(raw)
	}
}

func BenchmarkParseDeviceConfigDefaults(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = parseDeviceConfig(nil)
	}
}

// --- Decode ASDU ---

func BenchmarkDecodeASDU(b *testing.B) {
	d := NewICE104Decoder()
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
		_ = d.DecodeASDU(a)
	}
}

// --- Decoder helpers ---

func BenchmarkParseAddress(b *testing.B) {
	d := NewICE104Decoder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = d.ParseAddress("0x0102")
	}
}

func BenchmarkPointKey(b *testing.B) {
	d := NewICE104Decoder()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = d.PointKey(typeM_ME_NC_1, uint32(i%65536))
	}
}

func BenchmarkPointMeta(b *testing.B) {
	d := NewICE104Decoder()
	p := model.Point{Address: "0x10", Group: "M_ME_NB_1", DataType: "INT16"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = d.PointMeta(p)
	}
}

// --- Resolve type ---

func BenchmarkResolveTypeID(b *testing.B) {
	names := []string{"M_ME_NC_1", "M_SP_NA_1", "M_IT_TB_1", "C_SE_NB_1", ""}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = resolveTypeID(names[i%len(names)], "FLOAT")
	}
}

func BenchmarkResolveCommandTypeID(b *testing.B) {
	names := []string{"C_SC_NA_1", "C_SE_NC_1", ""}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = resolveCommandTypeID(names[i%len(names)], "BOOL")
	}
}

// --- Transport cache ---

func BenchmarkTransportStore(b *testing.B) {
	tr := &ICE104Transport{cache: make(map[string]cachedPoint, 1024)}
	dec := NewICE104Decoder()
	cp := cachedPoint{TypeID: typeM_ME_NC_1, IOA: 1, Value: 42.0, Quality: "Good"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cp.IOA = uint32(i % 65536)
		_ = dec.PointKey(cp.TypeID, cp.IOA)
		tr.store(cp)
	}
}

func BenchmarkTransportGet(b *testing.B) {
	tr := &ICE104Transport{cache: make(map[string]cachedPoint)}
	dec := NewICE104Decoder()
	for i := uint32(0); i < 1024; i++ {
		cp := cachedPoint{TypeID: typeM_ME_NC_1, IOA: i, Value: float64(i)}
		tr.store(cp)
	}
	key := dec.PointKey(typeM_ME_NC_1, 512)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = tr.GetCached(key)
	}
}

// --- Scheduler WritePoint type dispatch ---

func BenchmarkCommandBool(b *testing.B) {
	vals := []any{true, false, "1", "on", "off", 0, 1, 1.0, 0.0}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = commandBool(vals[i%len(vals)])
	}
}

func BenchmarkCommandFloat(b *testing.B) {
	vals := []any{float64(0.5), float32(0.3), int(1), int64(-1), "0.75"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = commandFloat(vals[i%len(vals)])
	}
}

// --- Driver / Scheduler ---

func BenchmarkDriverInit(b *testing.B) {
	cfg := modelDriverConfig()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d := &ICE104Driver{}
		_ = d.Init(cfg)
	}
}

func BenchmarkReadPointsNoConnect(b *testing.B) {
	ctx := context.Background()
	d := &ICE104Driver{}
	_ = d.Init(modelDriverConfig())
	d.transport.connected.Store(true)
	points := []model.Point{
		{ID: "p1", Address: "1", Group: "M_ME_NC_1", DataType: "FLOAT", ReportMode: "event"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = d.ReadPointsWithOptions(ctx, points, ReadOptions{SkipGeneralCall: true})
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

// --- Options ---

func BenchmarkConnectOptionsDefaults(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		o := ConnectOptions{}
		_ = o.getTimeout(0)
		_ = o.getPollInterval()
	}
}

func BenchmarkReadOptionsDefaults(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		o := ReadOptions{}
		_ = o.getTimeout(0)
		_ = o.getPollInterval()
	}
}

// --- toModelValue ---

func BenchmarkToModelValue(b *testing.B) {
	d := NewICE104Decoder()
	p := model.Point{ID: "pt-" + strconv.Itoa(b.N)}
	cp := cachedPoint{Value: 42.0, Quality: "Good"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = d.ToModelValue(p, cp)
	}
}

// --- driver config getMetrics ---

func BenchmarkGetConnectionMetrics(b *testing.B) {
	d := &ICE104Driver{}
	_ = d.Init(modelDriverConfig())
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.GetConnectionMetrics()
	}
}

// Ensure driver implements interface
var _ driver.Driver = (*ICE104Driver)(nil)