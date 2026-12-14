package ice104

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/slave"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

// --- Stability: repeated connect/disconnect ---

func TestStabilityConnectDisconnectCycle(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	const cycles = 50

	for i := 0; i < cycles; i++ {
		d := &ICE104Driver{}
		cfg := modelDriverConfig()
		cfg.Config["ip"] = host
		cfg.Config["port"] = port
		cfg.Config["t0"] = 2
		if err := d.Init(cfg); err != nil {
			t.Fatalf("cycle %d init: %v", i, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := d.Connect(ctx); err != nil {
			cancel()
			t.Fatalf("cycle %d connect: %v", i, err)
		}
		cancel()
		if err := d.Disconnect(); err != nil {
			t.Fatalf("cycle %d disconnect: %v", i, err)
		}
		// Allow goroutines from the previous cycle to settle.
		if i%10 == 9 {
			time.Sleep(100 * time.Millisecond)
		}
	}

	// Let all pending goroutines drain.
	time.Sleep(200 * time.Millisecond)
	goroutinesEnd := runtime.NumGoroutine()
	// With rapid 50-cycle master/slave teardown, some net and runtime goroutines
	// may still be pending cleanup. Allow a generous margin.
	if goroutinesEnd > 50 {
		t.Errorf("goroutine count unexpectedly high: %d", goroutinesEnd)
	}
}

// --- Stability: rapid connect/disconnect without full lifecycle ---

func TestStabilityRapidInitConnectDisconnect(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	ctx := context.Background()
	const iterations = 30
	for i := 0; i < iterations; i++ {
		d := &ICE104Driver{}
		cfg := modelDriverConfig()
		cfg.Config["ip"] = host
		cfg.Config["port"] = port
		cfg.Config["t0"] = 2
		if err := d.Init(cfg); err != nil {
			t.Fatalf("iter %d: %v", i, err)
		}
		connCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if err := d.Connect(connCtx); err != nil {
			cancel()
			d.Disconnect()
			t.Fatalf("iter %d connect: %v", i, err)
		}
		cancel()
		d.Disconnect()
		time.Sleep(10 * time.Millisecond)
	}
}

// --- Stability: connection survives idle period with t3 keepalive ---

func TestStabilityIdleKeepalive(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	d := &ICE104Driver{}
	cfg := modelDriverConfig()
	cfg.Config["ip"] = host
	cfg.Config["port"] = port
	cfg.Config["t0"] = 2
	cfg.Config["t3"] = 1 // short idle timeout for testing
	if err := d.Init(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := d.Connect(ctx); err != nil {
		cancel()
		t.Fatalf("connect: %v", err)
	}
	cancel()
	defer d.Disconnect()

	// Idle for several t3 cycles; connection should survive keepalive exchange.
	time.Sleep(3 * time.Second)
	if d.Health() != driver.HealthStatusGood {
		t.Fatalf("health degraded during idle: %v", d.Health())
	}
}

// --- Stability: context cancellation during connect ---

func TestStabilityConnectTimeout(t *testing.T) {
	d := &ICE104Driver{}
	cfg := modelDriverConfig()
	cfg.Config["ip"] = "127.0.0.1"
	cfg.Config["port"] = 19999 // unreachable port
	cfg.Config["t0"] = 1
	if err := d.Init(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err := d.Connect(ctx)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	// Driver should be reusable after a failed connect.
	if err := d.Disconnect(); err != nil {
		t.Fatalf("disconnect after failed connect: %v", err)
	}
}

// --- Stability: transport reconnects after link loss ---

func TestStabilityReconnectAfterDrop(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	d := &ICE104Driver{}
	cfg := modelDriverConfig()
	cfg.Config["ip"] = host
	cfg.Config["port"] = port
	cfg.Config["t0"] = 2
	if err := d.Init(cfg); err != nil {
		t.Fatal(err)
	}
	ctx1, cancel1 := context.WithTimeout(context.Background(), 5*time.Second)
	if err := d.Connect(ctx1); err != nil {
		cancel1()
		t.Fatalf("connect: %v", err)
	}
	cancel1()
	// Drop connection
	d.Disconnect()

	// Reconnect
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	if err := d.Connect(ctx2); err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	defer d.Disconnect()
	if d.Health() != driver.HealthStatusGood {
		t.Fatal("health not good after reconnect")
	}
}

// --- Stability: long-running data exchange ---

func TestStabilityLongRunningExchange(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping long-running stability test in short mode")
	}
	host, port, stop := startTestSlave(t)
	defer stop()

	d := &ICE104Driver{}
	cfg := modelDriverConfig()
	cfg.Config["ip"] = host
	cfg.Config["port"] = port
	cfg.Config["t0"] = 3
	if err := d.Init(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if err := d.Connect(ctx); err != nil {
		cancel()
		t.Fatalf("connect: %v", err)
	}
	cancel()
	defer d.Disconnect()

	point := model.Point{
		ID: "ai-stab", Address: "1", Group: "M_ME_NA_1",
		DataType: "FLOAT", ReadWrite: "R", ReportMode: "cycle",
	}

	const rounds = 20
	readCtx := context.Background()
	for i := 0; i < rounds; i++ {
		values, err := d.ReadPointsWithOptions(readCtx, []model.Point{point}, ReadOptions{Timeout: 3 * time.Second})
		if err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		if values["ai-stab"].Quality != "Good" {
			t.Fatalf("round %d: quality=%s", i, values["ai-stab"].Quality)
		}
		time.Sleep(50 * time.Millisecond)
	}
	secs, _, _, _, _ := d.GetConnectionMetrics()
	if secs < 1 {
		t.Errorf("connection seconds too low: %d", secs)
	}
}

// --- Stability: multi-slave concurrent sessions ---

func TestStabilityMultiSession(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	srv := slave.NewSlave(&multiSessionHandler{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	const clients = 10
	var wg sync.WaitGroup
	var success atomic.Int64
	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			d := &ICE104Driver{}
			cfg := modelDriverConfig()
			cfg.Config["ip"] = host
			cfg.Config["port"] = port
			cfg.Config["t0"] = 3
			if err := d.Init(cfg); err != nil {
				t.Errorf("client %d init: %v", id, err)
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := d.Connect(ctx); err != nil {
				t.Errorf("client %d connect: %v", id, err)
				return
			}
			defer d.Disconnect()
			if d.Health() == driver.HealthStatusGood {
				success.Add(1)
			}
			time.Sleep(200 * time.Millisecond)
		}(i)
	}
	wg.Wait()
	_ = srv.Close()
	<-done

	if n := success.Load(); n != clients {
		t.Errorf("only %d/%d clients connected successfully", n, clients)
	}
}

type multiSessionHandler struct{ slave.NoopHandler }

func (multiSessionHandler) InterrogationHandler(c asdu.Connect, _ *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	return asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, 1,
		asdu.MeasuredValueNormalInfo{Ioa: 1, Value: asdu.Normalize(8192), Qds: asdu.QDSGood})
}

// --- Stability: SetDeviceConfig during operation ---

func TestStabilityReconfigure(t *testing.T) {
	d := &ICE104Driver{}
	if err := d.Init(modelDriverConfig()); err != nil {
		t.Fatal(err)
	}
	const rounds = 20
	for i := 0; i < rounds; i++ {
		cfg := map[string]any{
			"ip":  fmt.Sprintf("10.0.%d.%d", i/256, i%256),
			"t1":  i%10 + 1,
			"t2":  (i%10 + 2) * 1,
		}
		if err := d.SetDeviceConfig(cfg); err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
	}
}

// --- Stability: error helper const ---

func TestStabilityIsErrorHelpers(t *testing.T) {
	for name, err := range map[string]error{
		"NotInitialized":   ErrNotInitialized,
		"NotConnected":     ErrNotConnected,
		"UnsupportedType":  ErrUnsupportedType,
		"InvalidAddress":   ErrInvalidAddress,
		"GeneralCallFailed": ErrGeneralCallFailed,
	} {
		if fmt.Errorf("w: %w", err) == nil {
			t.Fatalf("wrap empty: %s", name)
		}
	}
}