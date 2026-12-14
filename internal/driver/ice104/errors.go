// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package ice104

import "errors"

// Sentinel errors returned by the driver. Callers should use errors.Is or the
// IsXxx helpers rather than matching error strings. This follows the sentinel
// error convention used by ecmd (ErrNoFrame / IsNoFrame) in the companion
// edgeCore protocol libraries.
var (
	// ErrNotInitialized means Init has not been called on the driver.
	ErrNotInitialized = errors.New("ice104 driver not initialized")
	// ErrNotConnected means the master link is not established or STARTDT has
	// not been confirmed.
	ErrNotConnected = errors.New("ice104 not connected")
	// ErrUnsupportedType means a point's Group/DataType has no matching IEC
	// 60870-5-104 command type identifier.
	ErrUnsupportedType = errors.New("ice104 unsupported command type")
	// ErrInvalidAddress means a point address cannot be parsed as an IOA.
	ErrInvalidAddress = errors.New("ice104 invalid information object address")
	// ErrGeneralCallFailed means sending C_IC_NA_1 failed before waiting for
	// its activation termination.
	ErrGeneralCallFailed = errors.New("ice104 general call failed")
)

// IsNotInitialized reports whether err wraps ErrNotInitialized.
func IsNotInitialized(err error) bool { return errors.Is(err, ErrNotInitialized) }

// IsNotConnected reports whether err wraps ErrNotConnected.
func IsNotConnected(err error) bool { return errors.Is(err, ErrNotConnected) }

// IsUnsupportedType reports whether err wraps ErrUnsupportedType.
func IsUnsupportedType(err error) bool { return errors.Is(err, ErrUnsupportedType) }

// IsInvalidAddress reports whether err wraps ErrInvalidAddress.
func IsInvalidAddress(err error) bool { return errors.Is(err, ErrInvalidAddress) }

// IsGeneralCallFailed reports whether err wraps ErrGeneralCallFailed.
func IsGeneralCallFailed(err error) bool { return errors.Is(err, ErrGeneralCallFailed) }
