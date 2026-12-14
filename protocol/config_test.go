// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package protocol

import (
	"testing"
	"time"
)

// baseValid returns a config that satisfies all per-parameter ranges and the
// IEC cross-parameter constraints.
func baseValid() Config {
	return Config{
		ConnectTimeout0:   5 * time.Second,
		SendUnAckLimitK:   12,
		SendUnAckTimeout1: 15 * time.Second,
		RecvUnAckLimitW:   8,
		RecvUnAckTimeout2: 10 * time.Second,
		IdleTimeout3:      20 * time.Second,
	}
}

func TestConfig_CrossConstraints(t *testing.T) {
	t.Run("default and valid base config pass", func(t *testing.T) {
		base := baseValid()
		if err := base.Valid(); err != nil {
			t.Fatalf("base config rejected: %v", err)
		}
		def := DefaultConfig()
		if err := def.Valid(); err != nil {
			t.Fatalf("default config rejected: %v", err)
		}
	})

	t.Run("w must be <= 2/3 k", func(t *testing.T) {
		cfg := baseValid()
		cfg.RecvUnAckLimitW = 9 // 2/3*12 = 8
		if err := cfg.Valid(); err == nil {
			t.Fatal("expected error for w=9 > 2/3 k=12")
		}
		// boundary: w == 2/3 k passes
		cfg.RecvUnAckLimitW = 8
		if err := cfg.Valid(); err != nil {
			t.Fatalf("w=8 (== 2/3 k) should pass: %v", err)
		}
	})

	t.Run("tiny k keeps w=1 usable", func(t *testing.T) {
		cfg := baseValid()
		cfg.SendUnAckLimitK = 1
		cfg.RecvUnAckLimitW = 1
		if err := cfg.Valid(); err != nil {
			t.Fatalf("k=1,w=1 should pass (2/3 rule floored to 1): %v", err)
		}
		cfg.SendUnAckLimitK = 2
		cfg.RecvUnAckLimitW = 2 // floor(2*2/3)=1
		if err := cfg.Valid(); err == nil {
			t.Fatal("expected error for k=2,w=2")
		}
	})

	t.Run("t2 must be less than t1", func(t *testing.T) {
		cfg := baseValid()
		cfg.RecvUnAckTimeout2 = cfg.SendUnAckTimeout1
		if err := cfg.Valid(); err == nil {
			t.Fatal("expected error for t2 == t1")
		}
		cfg.RecvUnAckTimeout2 = cfg.SendUnAckTimeout1 + time.Second
		if err := cfg.Valid(); err == nil {
			t.Fatal("expected error for t2 > t1")
		}
		cfg.RecvUnAckTimeout2 = cfg.SendUnAckTimeout1 - time.Second
		if err := cfg.Valid(); err != nil {
			t.Fatalf("t2 < t1 should pass: %v", err)
		}
	})

	t.Run("t3 must be greater than t1", func(t *testing.T) {
		cfg := baseValid()
		cfg.IdleTimeout3 = cfg.SendUnAckTimeout1
		if err := cfg.Valid(); err == nil {
			t.Fatal("expected error for t3 == t1")
		}
		cfg.IdleTimeout3 = cfg.SendUnAckTimeout1 - time.Second
		if err := cfg.Valid(); err == nil {
			t.Fatal("expected error for t3 < t1")
		}
		cfg.IdleTimeout3 = cfg.SendUnAckTimeout1 + time.Second
		if err := cfg.Valid(); err != nil {
			t.Fatalf("t3 > t1 should pass: %v", err)
		}
	})
}

func TestConfig_ChannelCapacity(t *testing.T) {
	cases := []struct {
		name  string
		n     uint16
		shift uint
		want  int
	}{
		{"default k << 5", 12, 5, 384},
		{"default w << 4", 8, 4, 128},
		// uint16 arithmetic would wrap 4096<<4 to 0; int arithmetic must not
		{"k=4096 << 4 would wrap uint16", 4096, 4, 4096},
		{"k=32767 << 5 clamped to budget", 32767, 5, MaxChannelCapacity},
		{"w=32767 << 4 clamped to budget", 32767, 4, MaxChannelCapacity},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ChannelCapacity(c.n, c.shift); got != c.want {
				t.Fatalf("ChannelCapacity(%d, %d) = %d, want %d", c.n, c.shift, got, c.want)
			}
			if got := ChannelCapacity(c.n, c.shift); got < 1 || got > MaxChannelCapacity {
				t.Fatalf("capacity %d out of bounds [1, %d]", got, MaxChannelCapacity)
			}
		})
	}
}
