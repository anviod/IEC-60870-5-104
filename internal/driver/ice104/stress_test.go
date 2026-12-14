package ice104

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/slave"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

// --- Stress: concurrent cache read/write ---

func TestStressConcurrentCacheRaces(t *testing.T) {
	tr := &ICE104Transport{cache: make(map[string]cachedPoint, 4096)}
	dec := NewICE104Decoder()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const workers = 20
	const ops = 500
	var wg sync.WaitGroup

	// Writers
	for w := 0; w < workers/2; w++ {
		wg.Add(1)
		go func(base uint32) {
			defer wg.Done()
			for i := uint32(0); i < ops; i++ {
				select {
				case <-ctx.Done():
					return
				default:
				}
				cp := cachedPoint{TypeID: typeM_ME_NC_1, IOA: base*10000 + i%65536, Value: float64(i)}
				tr.store(cp)
			}
		}(uint32(w))
	}

	// Readers
	for w := workers / 2; w < workers; w++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			key := dec.PointKey(typeM_ME_NC_1, uint32(offset))
			for i := 0; i < ops; i++ {
				select {
				case <-ctx.Done():
					return
				default:
				}
				_, _ = tr.GetCached(key)
			}
		}(w * 100)
	}
	wg.Wait()
}

// --- Stress: concurrent GetConnectionMetrics ---

func TestStressConcurrentMetrics(t *testing.T) {
	tr := &ICE104Transport{}
	const workers = 10
	const calls = 100
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < calls; j++ {
				tr.GetConnectionMetrics()
			}
		}()
	}
	wg.Wait()
}

// --- Stress: concurrent decode ---

func TestStressConcurrentDecodeASDU(t *testing.T) {
	d := NewICE104Decoder()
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
				_ = d.DecodeASDU(a)
			}
		}()
	}
	wg.Wait()
}

// --- Stress: concurrent config parsing ---

func TestStressConcurrentConfigParse(t *testing.T) {
	raw := map[string]any{
		"ip":            "192.168.1.100",
		"port":          2405,
		"commonAddress": 3,
		"t0":            5,
		"t1":            10,
		"k":             20,
		"w":             12,
	}
	const workers = 8
	const rounds = 1000
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				_ = parseDeviceConfig(raw)
			}
		}()
	}
	wg.Wait()
}

// --- Stress: rapid frame parse ---

func TestStressRapidFrameParse(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping in short mode")
	}
	const frames = 50000
	for i := 0; i < frames; i++ {
		s := protocol.NewSFrame(uint16(i & 32767))
		if len(s) != 6 {
			t.Fatalf("bad s-frame len: %d", len(s))
		}
		apci, _ := protocol.ParseAPDU(s)
		if _, ok := apci.(protocol.SAPCI); !ok {
			t.Fatalf("not SAPCI: %T", apci)
		}
	}
}

// --- Stress: buffer pool under pressure ---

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

// --- Stress: high-rate readpoints on cached data ---

func TestStressReadPointsParallel(t *testing.T) {
	d := &ICE104Driver{}
	if err := d.Init(modelDriverConfig()); err != nil {
		t.Fatal(err)
	}
	d.transport.connected.Store(true)
	// Pre-populate cache
	for i := uint32(1); i <= 100; i++ {
		cp := cachedPoint{TypeID: typeM_ME_NC_1, IOA: i, Value: float64(i), Quality: "Good"}
		d.transport.store(cp)
	}

	const workers = 12
	const rounds = 50
	var wg sync.WaitGroup
	var readFail atomic.Int64
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			points := []model.Point{
				{ID: "p", Address: strconv.Itoa((w % 100) + 1), Group: "M_ME_NC_1", DataType: "FLOAT", ReportMode: "event"},
			}
			for i := 0; i < rounds; i++ {
				vals, err := d.ReadPointsWithOptions(context.Background(), points, ReadOptions{SkipGeneralCall: true})
				if err != nil {
					readFail.Add(1)
					continue
				}
				if vals["p"].Quality != "Good" {
					readFail.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if n := readFail.Load(); n > 0 {
		t.Errorf("read failures: %d", n)
	}
}

// --- Stress: concurrent slave sessions with data flow ---

func TestStressMultiSessionFlood(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping stress test in short mode")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	srv := slave.NewSlave(&stressFloodHandler{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	const clients = 16
	var wg sync.WaitGroup
	var connected atomic.Int64
	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := &ICE104Driver{}
			cfg := modelDriverConfig()
			cfg.Config["ip"] = host
			cfg.Config["port"] = port
			cfg.Config["t0"] = 4
			if err := d.Init(cfg); err != nil {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			if err := d.Connect(ctx); err != nil {
				return
			}
			defer d.Disconnect()
			connected.Add(1)
			// Read a few rounds
			point := model.Point{
				ID: "ai", Address: "1", Group: "M_ME_NA_1",
				DataType: "FLOAT", ReadWrite: "R", ReportMode: "cycle",
			}
			for r := 0; r < 3; r++ {
				_, _ = d.ReadPointsWithOptions(ctx, []model.Point{point}, ReadOptions{Timeout: 2 * time.Second})
			}
		}()
	}
	wg.Wait()
	_ = srv.Close()
	<-done
	if c := connected.Load(); c < clients/2 {
		t.Errorf("only %d/%d clients connected", c, clients)
	}
}

type stressFloodHandler struct{ slave.NoopHandler }

func (stressFloodHandler) InterrogationHandler(c asdu.Connect, _ *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	return asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, 1,
		asdu.MeasuredValueNormalInfo{Ioa: 1, Value: asdu.Normalize(8192), Qds: asdu.QDSGood})
}

// --- Stress: seq counter wraparound ---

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

// --- Stress: sync.Pool under race detector pressure ---

func TestStressPoolLimit(t *testing.T) {
	const rounds = 2000
	for i := 0; i < rounds; i++ {
		f1 := protocol.AcquireReceiveFrame()
		f2 := protocol.AcquireReceiveFrame()
		protocol.ReleaseReceiveFrame(f1)
		protocol.ReleaseReceiveFrame(f2)
	}
}