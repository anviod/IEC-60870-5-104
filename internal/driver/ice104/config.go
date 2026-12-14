package ice104

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
)

// Default values for the device configuration. Keeping them as named
// constants follows the convention used by the other edgeCore protocol
// libraries (for example ecmd.DefaultFramelossTries and datalink.DefaultPort)
// so callers can refer to a default instead of duplicating a magic number.
const (
	DefaultIP                         = "127.0.0.1"
	DefaultCommonAddress       uint16 = 1
	DefaultGeneralCallInterval        = 300 * time.Second
	DefaultClockSyncInterval          = 600 * time.Second
	DefaultPulseInterval              = 300 * time.Second
	DefaultT0                         = 10 * time.Second
	DefaultT1                         = 15 * time.Second
	DefaultT2                         = 10 * time.Second
	DefaultT3                         = 20 * time.Second
	DefaultK                   uint16 = 12
	DefaultW                   uint16 = 8
	DefaultMaxRetries                 = 3
	DefaultRetryInterval              = time.Second

	// DefaultConnectPollInterval is how often Connect checks for STARTDT
	// confirmation. It is deliberately short: the TCP work is event driven.
	DefaultConnectPollInterval = 10 * time.Millisecond
	// DefaultPointPollInterval is how often ReadPoints re-checks the shadow
	// cache while waiting for an interrogation response.
	DefaultPointPollInterval = 20 * time.Millisecond
)

// deviceConfig is the IEC 104 device configuration carried in
// model.DriverConfig.Config. Keys and defaults follow edgeCore's ice104 driver.
type deviceConfig struct {
	IP                  string
	Port                int
	CommonAddress       uint16
	GeneralCallInterval time.Duration
	ClockSyncInterval   time.Duration
	PulseInterval       time.Duration
	T0                  time.Duration
	T1                  time.Duration
	T2                  time.Duration
	T3                  time.Duration
	K                   uint16
	W                   uint16
	MaxRetries          int
	RetryInterval       time.Duration
}

func parseDeviceConfig(raw map[string]any) deviceConfig {
	cfg := deviceConfig{
		IP:                  DefaultIP,
		Port:                protocol.Port,
		CommonAddress:       DefaultCommonAddress,
		GeneralCallInterval: DefaultGeneralCallInterval,
		ClockSyncInterval:   DefaultClockSyncInterval,
		PulseInterval:       DefaultPulseInterval,
		T0:                  DefaultT0,
		T1:                  DefaultT1,
		T2:                  DefaultT2,
		T3:                  DefaultT3,
		K:                   DefaultK,
		W:                   DefaultW,
		MaxRetries:          DefaultMaxRetries,
		RetryInterval:       DefaultRetryInterval,
	}
	if len(raw) == 0 {
		return cfg
	}

	if v, ok := firstString(raw, "ip", "host").(string); ok && v != "" {
		cfg.IP = v
	}
	cfg.Port = intFromAny(firstAny(raw, "port"), cfg.Port)
	commonAddress := intFromAny(firstAny(raw, "commonAddress", "common_address", "ca"), int(cfg.CommonAddress))
	if commonAddress < 0 {
		commonAddress = 0
	} else if commonAddress > 65535 {
		commonAddress = 65535
	}
	cfg.CommonAddress = uint16(commonAddress)

	cfg.GeneralCallInterval = secondsFromAny(firstAny(raw, "generalCallInterval", "general_call_interval"), cfg.GeneralCallInterval)
	cfg.ClockSyncInterval = secondsFromAny(firstAny(raw, "clockSyncInterval", "clock_sync_interval"), cfg.ClockSyncInterval)
	cfg.PulseInterval = secondsFromAny(firstAny(raw, "pulseInterval", "pulse_interval"), cfg.PulseInterval)
	cfg.T0 = secondsFromAny(raw["t0"], cfg.T0)
	cfg.T1 = secondsFromAny(raw["t1"], cfg.T1)
	cfg.T2 = secondsFromAny(raw["t2"], cfg.T2)
	cfg.T3 = secondsFromAny(raw["t3"], cfg.T3)

	k := intFromAny(raw["k"], int(cfg.K))
	if k < int(protocol.SendUnAckLimitKMin) || k > int(protocol.SendUnAckLimitKMax) {
		k = int(cfg.K)
	}
	cfg.K = uint16(k)
	w := intFromAny(raw["w"], int(cfg.W))
	if w < int(protocol.RecvUnAckLimitWMin) || w > int(protocol.RecvUnAckLimitWMax) {
		w = int(cfg.W)
	}
	cfg.W = uint16(w)
	cfg.MaxRetries = intFromAny(firstAny(raw, "maxRetries", "max_retries"), cfg.MaxRetries)
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = DefaultMaxRetries
	}
	cfg.RetryInterval = millisFromAny(firstAny(raw, "retryInterval", "retry_interval"), cfg.RetryInterval)
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = DefaultRetryInterval
	}
	return cfg
}

func (c deviceConfig) remoteAddr() string {
	return fmt.Sprintf("%s:%d", c.IP, c.Port)
}

// protocolConfig converts device-level configuration into link parameters.
func (c deviceConfig) protocolConfig() protocol.Config {
	return protocol.Config{
		ConnectTimeout0:   c.T0,
		SendUnAckLimitK:   c.K,
		SendUnAckTimeout1: c.T1,
		RecvUnAckLimitW:   c.W,
		RecvUnAckTimeout2: c.T2,
		IdleTimeout3:      c.T3,
	}
}

func firstAny(cfg map[string]any, keys ...string) any {
	for _, key := range keys {
		if v, ok := cfg[key]; ok {
			return v
		}
	}
	return nil
}

func firstString(cfg map[string]any, keys ...string) any {
	for _, key := range keys {
		if v, ok := cfg[key].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return nil
}

func intFromAny(v any, fallback int) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return parsed
		}
	}
	return fallback
}

func secondsFromAny(v any, fallback time.Duration) time.Duration {
	n := intFromAny(v, -1)
	if n < 0 {
		return fallback
	}
	if n == 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

func millisFromAny(v any, fallback time.Duration) time.Duration {
	n := intFromAny(v, -1)
	if n < 0 {
		return fallback
	}
	return time.Duration(n) * time.Millisecond
}
