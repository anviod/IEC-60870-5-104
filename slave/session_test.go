// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package slave

import (
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/protocol"
)

// TestSlaveSetConfigInvalidSurfacesAtStart verifies an invalid config is not
// silently replaced by defaults but reported by Start.
func TestSlaveSetConfigInvalidSurfacesAtStart(t *testing.T) {
	srv := NewSlave(NoopHandler{})
	srv.SetConfig(protocol.Config{
		ConnectTimeout0:   5 * time.Second,
		SendUnAckLimitK:   12,
		SendUnAckTimeout1: 15 * time.Second,
		RecvUnAckLimitW:   12, // violates w <= 2/3 k
		RecvUnAckTimeout2: 10 * time.Second,
		IdleTimeout3:      20 * time.Second,
	})
	if err := srv.Start("127.0.0.1:0"); err == nil {
		t.Fatal("Start must fail with an invalid config")
	}
	// a valid config clears the error
	srv.SetConfig(protocol.DefaultConfig())
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start after valid config should succeed: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}
