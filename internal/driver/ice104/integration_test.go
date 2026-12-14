package ice104

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/slave"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

type giSlaveHandler struct{ slave.NoopHandler }

func (giSlaveHandler) InterrogationHandler(c asdu.Connect, _ *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	// 0.25 in normalized representation, IOA=1.
	return asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, 1,
		asdu.MeasuredValueNormalInfo{
			Ioa:   1,
			Value: asdu.Normalize(8192),
			Qds:   asdu.QDSGood,
		})
}

func startTestSlave(t *testing.T) (host string, port int, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := slave.NewSlave(giSlaveHandler{}).SetParams(asdu.ParamsWide)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err = strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	return host, port, func() {
		_ = srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

// TestICE104ReadPointsFromSlave exercises the exact edgeCore path:
// Init -> Connect -> ReadPoints over a real TCP link to an IEC 104 slave.
func TestICE104ReadPointsFromSlave(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	d := NewICE104Driver()
	cfg := modelDriverConfig()
	cfg.Config["ip"] = host
	cfg.Config["port"] = port
	cfg.Config["t0"] = 5
	cfg.Config["t1"] = 1
	if err := d.Init(cfg); err != nil {
		t.Fatal(err)
	}
	if err := d.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer d.Disconnect()
	if d.Health() != driver.HealthStatusGood {
		t.Fatalf("health = %v", d.Health())
	}

	point := model.Point{
		ID: "ai-1", Address: "1", Group: "M_ME_NA_1",
		DataType: "FLOAT", ReadWrite: "R", ReportMode: "cycle",
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		values, err := d.ReadPoints(ctx, []model.Point{point})
		if err != nil {
			t.Fatalf("read points: %v", err)
		}
		got, ok := values["ai-1"]
		if ok && got.Quality == "Good" {
			v, ok := got.Value.(float64)
			if !ok || v < 0.24 || v > 0.26 {
				t.Fatalf("unexpected value: %#v", got.Value)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("value never refreshed: %+v", values)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestICE104ReadPointsInvalidAddress(t *testing.T) {
	d := &ICE104Driver{}
	if err := d.Init(modelDriverConfig()); err != nil {
		t.Fatal(err)
	}
	// No link is needed: the scheduler marks malformed addresses Bad before
	// attempting to read the cache.
	d.transport.connected.Store(true)
	values, err := d.ReadPoints(context.Background(), []model.Point{
		{ID: "bad", Address: "not-a-number", Group: "M_SP_NA_1", ReportMode: "event"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := values["bad"].Quality; got != "Bad" {
		t.Fatalf("quality = %q", got)
	}
}
