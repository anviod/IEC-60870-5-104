package ice104

import (
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
)

func TestParseDeviceConfigDefaults(t *testing.T) {
	cfg := parseDeviceConfig(nil)
	if cfg.IP != "127.0.0.1" || cfg.Port != protocol.Port || cfg.CommonAddress != 1 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.T0 != 10*time.Second || cfg.T1 != 15*time.Second || cfg.T2 != 10*time.Second || cfg.T3 != 20*time.Second {
		t.Fatalf("unexpected timers: %+v", cfg)
	}
	if cfg.K != 12 || cfg.W != 8 {
		t.Fatalf("unexpected window: k=%d w=%d", cfg.K, cfg.W)
	}
}

func TestParseDeviceConfigOverrides(t *testing.T) {
	cfg := parseDeviceConfig(map[string]any{
		"ip":            "192.168.1.10",
		"port":          "2405",
		"commonAddress": 2,
		"t0":            5,
		"t1":            6,
		"k":             20,
		"w":             12,
		"retryInterval": 200,
	})
	if cfg.remoteAddr() != "192.168.1.10:2405" || cfg.CommonAddress != 2 {
		t.Fatalf("unexpected target: %+v", cfg)
	}
	if cfg.T0 != 5*time.Second || cfg.T1 != 6*time.Second || cfg.K != 20 || cfg.W != 12 {
		t.Fatalf("unexpected timers/window: %+v", cfg)
	}
	if cfg.RetryInterval != 200*time.Millisecond {
		t.Fatalf("retry interval = %s", cfg.RetryInterval)
	}
	link := cfg.protocolConfig()
	if err := link.Valid(); err != nil {
		t.Fatalf("protocol config invalid: %v", err)
	}
	if link.ConnectTimeout0 != 5*time.Second || link.SendUnAckLimitK != 20 {
		t.Fatalf("unexpected link params: %+v", link)
	}
}

func TestParseDeviceConfigClamps(t *testing.T) {
	cfg := parseDeviceConfig(map[string]any{
		"commonAddress": 70000,
		"k":             -1,
		"w":             0,
	})
	if cfg.CommonAddress != 65535 {
		t.Fatalf("common address = %d", cfg.CommonAddress)
	}
	if cfg.K != 12 || cfg.W != 8 {
		t.Fatalf("invalid k/w not replaced by defaults: %d/%d", cfg.K, cfg.W)
	}
}
