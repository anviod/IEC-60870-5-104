// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package ice104

import "time"

// ReadOptions tunes a single ReadPoints call. Zero values select the device
// defaults, matching the Options convention used by the companion edgeCore
// protocol libraries (for example ecmd.Options).
type ReadOptions struct {
	// Timeout bounds the whole read, including the general call wait and the
	// shadow-cache wait. Zero uses the device T1 timer.
	Timeout time.Duration
	// PollInterval is the shadow-cache check interval. Zero uses
	// DefaultPointPollInterval.
	PollInterval time.Duration
	// SkipGeneralCall suppresses C_IC_NA_1 for polled points. Spontaneous and
	// subscribed points still read the shadow cache. Zero keeps the default
	// behaviour, which is to send a general call.
	SkipGeneralCall bool
}

func (o ReadOptions) getTimeout(fallback time.Duration) time.Duration {
	if o.Timeout <= 0 {
		return fallback
	}
	return o.Timeout
}

func (o ReadOptions) getPollInterval() time.Duration {
	if o.PollInterval <= 0 {
		return DefaultPointPollInterval
	}
	return o.PollInterval
}

// ConnectOptions tunes a single Connect call. Zero values select the device
// defaults.
type ConnectOptions struct {
	// Timeout bounds waiting for STARTDT confirmation. Zero uses T0.
	Timeout time.Duration
	// PollInterval is the STARTDT confirmation check interval. Zero uses
	// DefaultConnectPollInterval.
	PollInterval time.Duration
}

func (o ConnectOptions) getTimeout(fallback time.Duration) time.Duration {
	if o.Timeout <= 0 {
		return fallback
	}
	return o.Timeout
}

func (o ConnectOptions) getPollInterval() time.Duration {
	if o.PollInterval <= 0 {
		return DefaultConnectPollInterval
	}
	return o.PollInterval
}
