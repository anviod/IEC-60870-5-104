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

// --- Race: transport cache concurrent store + get ---

func TestRaceTransportCache(t *testing.T) {
	tr := &ICE104Transport{cache: make(map[string]cachedPoint, 1024)}
	dec := NewICE104Decoder()
	const workers = 10
	const iters = 300
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers/2; w++ {
		go func(base uint32) {
			defer wg.Done()
			for i := uint32(0); i < iters; i++ {
				cp := cachedPoint{TypeID: typeM_ME_NC_1, IOA: base*5000 + i%65536, Value: float64(i)}
				tr.store(cp)
			}
		}(uint32(w))
	}
	for w := workers / 2; w < workers; w++ {
		go func(key string) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				_, _ = tr.GetCached(key)
			}
		}(dec.PointKey(typeM_ME_NC_1, 100))
	}
	wg.Wait()
}

// --- Race: GI signal channel against disconnect ---

func TestRaceGISignal(t *testing.T) {
	tr := &ICE104Transport{cache: make(map[string]cachedPoint)}
	const rounds = 200
	for i := 0; i < rounds; i++ {
		tr.beginGI()
		go tr.signalGIDone()
		tr.cancelGI()
	}
}

// --- Race: connection state atomic ---

func TestRaceConnectionState(t *testing.T) {
	tr := &ICE104Transport{}
	const rounds = 500
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			tr.connected.Store(i%2 == 0)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			_ = tr.IsConnected()
		}
	}()
	wg.Wait()
}

// --- Race: reconnect count increment ---

func TestRaceReconnectCount(t *testing.T) {
	tr := &ICE104Transport{}
	const rounds = 500
	var wg sync.WaitGroup
	wg.Add(4)
	for w := 0; w < 4; w++ {
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				tr.reconnectCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if n := tr.reconnectCount.Load(); n != 4*rounds {
		t.Errorf("reconnect count = %d, want %d", n, 4*rounds)
	}
}

// --- Race: updated metrics concurrently ---

func TestRaceMetricsConcurrent(t *testing.T) {
	tr := &ICE104Transport{}
	tr.connected.Store(true)
	tr.connectTime = time.Now()
	const workers = 8
	const rounds = 200
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				tr.GetConnectionMetrics()
			}
		}()
	}
	wg.Wait()
}

// --- Race: protocol buffer pool ---

func TestRaceBufferPool(t *testing.T) {
	const workers = 16
	const rounds = 500
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				f := protocol.AcquireReceiveFrame()
				f.Data = f.Buffer[:6]
				protocol.ReleaseReceiveFrame(f)
			}
		}()
	}
	wg.Wait()
	for i := 0; i < 64; i++ {
		f := protocol.AcquireReceiveFrame()
		if len(f.Buffer) != protocol.APDUSizeMax {
			t.Fatalf("corrupted buffer length: %d", len(f.Buffer))
		}
		protocol.ReleaseReceiveFrame(f)
	}
}

// --- Race: slave sessions map (broadcast Send vs Accept) ---

func TestRaceSlaveSessions(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	h := &raceSessionsHandler{}
	srv := slave.NewSlave(h)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const clients = 8
	var wg sync.WaitGroup
	var connected atomic.Int64

	// Concurrent connects
	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := &ICE104Driver{}
			cfg := modelDriverConfig()
			cfg.Config["ip"] = host
			cfg.Config["port"] = port
			cfg.Config["t0"] = 3
			if err := d.Init(cfg); err != nil {
				return
			}
			connCtx, c := context.WithTimeout(ctx, 6*time.Second)
			defer c()
			if err := d.Connect(connCtx); err != nil {
				return
			}
			defer d.Disconnect()
			connected.Add(1)
			time.Sleep(300 * time.Millisecond)
		}()
	}

	// Concurrent broadcast during connection setup
	go func() {
		for i := 0; i < 50; i++ {
			select {
			case <-ctx.Done():
				return
			default:
			}
			// Send a broadcast from slave side
			a := asdu.NewASDU(srv.Params(), asdu.Identifier{
				Type:       asdu.M_SP_NA_1,
				Variable:   asdu.VariableStruct{Number: 1},
				Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
				CommonAddr: 1,
			})
			a.AppendInfoObjAddr(1)
			a.AppendBytes(0x01)
			_ = srv.Send(a)
			time.Sleep(50 * time.Millisecond)
		}
	}()
	wg.Wait()
	_ = srv.Close()
	<-done
}

type raceSessionsHandler struct{ slave.NoopHandler }

func (raceSessionsHandler) InterrogationHandler(c asdu.Connect, _ *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	return asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, 1,
		asdu.MeasuredValueNormalInfo{Ioa: 1, Value: asdu.Normalize(8192), Qds: asdu.QDSGood})
}

// --- Race: concurrent config parse ---

func TestRaceConfigParse(t *testing.T) {
	const workers = 8
	const rounds = 500
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				_ = parseDeviceConfig(map[string]any{
					"ip":            "10.0.0.1",
					"port":          2404 + w,
					"commonAddress": w + 1,
				})
			}
		}()
	}
	wg.Wait()
}

// --- Race: SetDeviceConfig + Read concurrently ---

func TestRaceConfigReload(t *testing.T) {
	d := &ICE104Driver{}
	if err := d.Init(modelDriverConfig()); err != nil {
		t.Fatal(err)
	}
	d.transport.connected.Store(true)

	const rounds = 100
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			_ = d.SetDeviceConfig(map[string]any{"t1": i%10 + 1})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < rounds; i++ {
			d.GetConnectionMetrics()
			_ = d.Health()
		}
	}()
	wg.Wait()
}

// --- Race: slave special reconnect loop state transitions ---

func TestRaceSlaveSpecialState(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	srv := slave.NewSlave(&raceSessionsHandler{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	const rounds = 10
	for i := 0; i < rounds; i++ {
		d := &ICE104Driver{}
		cfg := modelDriverConfig()
		cfg.Config["ip"] = host
		cfg.Config["port"] = port
		cfg.Config["t0"] = 2
		if err := d.Init(cfg); err != nil {
			t.Fatal(err)
		}
		ctx, c := context.WithTimeout(context.Background(), 4*time.Second)
		if err := d.Connect(ctx); err != nil {
			c()
			d.Disconnect()
			t.Fatalf("round %d: %v", i, err)
		}
		c()
		// Trigger GI while another goroutine could be updating cache
		go func(drv *ICE104Driver) {
			p := []model.Point{{ID: "p", Address: "1", Group: "M_ME_NA_1", DataType: "FLOAT", ReportMode: "cycle"}}
			_, _ = drv.ReadPointsWithOptions(context.Background(), p, ReadOptions{Timeout: 2 * time.Second})
		}(d)
		time.Sleep(200 * time.Millisecond)
		d.Disconnect()
		time.Sleep(50 * time.Millisecond)
	}
	_ = srv.Close()
	<-done
}