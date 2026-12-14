// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package protocol

import (
	"errors"
)

// error defined
var (
	ErrUseClosedConnection = errors.New("use of closed connection")
	ErrBufferFulled        = errors.New("buffer is full")
	ErrNotActive           = errors.New("server is not active")
	// ErrShortAPDU indicates an APDU shorter than start(1)+length(1)+control
	// field(4) = 6 bytes was handed to ParseAPDU.
	ErrShortAPDU = errors.New("apdu shorter than 6 bytes")
)
