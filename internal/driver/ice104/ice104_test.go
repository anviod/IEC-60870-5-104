package ice104

import (
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

func modelDriverConfig() model.DriverConfig {
	return model.DriverConfig{
		ChannelID: "ch-iec104",
		Protocol:  "iec60870-5-104",
		Config: map[string]any{
			"ip":            "127.0.0.1",
			"port":          2404,
			"commonAddress": 1,
		},
	}
}

func TestICE104DriverRegistration(t *testing.T) {
	d, ok := driver.GetDriver("iec60870-5-104")
	if !ok || d == nil {
		t.Fatal("iec60870-5-104 driver not registered")
	}
}

func TestICE104DriverInitHealth(t *testing.T) {
	d := &ICE104Driver{}
	if err := d.Init(modelDriverConfig()); err != nil {
		t.Fatal(err)
	}
	if got := d.Health(); got != driver.HealthStatusBad {
		t.Fatalf("health before connect = %v, want Bad", got)
	}
	_, _, _, remote, _ := d.GetConnectionMetrics()
	if remote != "127.0.0.1:2404" {
		t.Fatalf("remote = %q", remote)
	}
}

func TestICE104DriverSetDeviceConfig(t *testing.T) {
	d := &ICE104Driver{}
	if err := d.Init(modelDriverConfig()); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDeviceConfig(map[string]any{"ip": "192.168.1.10", "port": 2405, "t1": 2}); err != nil {
		t.Fatal(err)
	}
	if got := d.transport.cfg.remoteAddr(); got != "192.168.1.10:2405" {
		t.Fatalf("remote = %q", got)
	}
	if d.transport.cfg.T1 != 2*time.Second {
		t.Fatalf("t1 = %s", d.transport.cfg.T1)
	}
}

func TestICE104DriverUninitialized(t *testing.T) {
	d := NewICE104Driver()
	if err := d.Connect(nil); err == nil {
		t.Fatal("expected error for uninitialized Connect")
	}
	if _, err := d.ReadPoints(nil, nil); err == nil {
		t.Fatal("expected error for uninitialized ReadPoints")
	}
}
