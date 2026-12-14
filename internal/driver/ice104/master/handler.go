// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

package master

import "github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"

// Handler receives ASDUs from the remote slave. One method per command type;
// ASDUHandler is the catch-all for monitored information (TI 1..40).
//
// 中文说明：Handler 是主站收到 ASDU 后的回调接口，按类型分发；
// ASDUHandler 用于处理遥测/遥信等监视方向报文。
type Handler interface {
	InterrogationHandler(asdu.Connect, *asdu.ASDU) error
	CounterInterrogationHandler(asdu.Connect, *asdu.ASDU) error
	ReadHandler(asdu.Connect, *asdu.ASDU) error
	TestCommandHandler(asdu.Connect, *asdu.ASDU) error
	ClockSyncHandler(asdu.Connect, *asdu.ASDU) error
	ResetProcessHandler(asdu.Connect, *asdu.ASDU) error
	DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU) error
	ASDUHandler(asdu.Connect, *asdu.ASDU) error
}

// NoopHandler is a Handler that ignores everything. Useful when only the
// driver-level value cache is needed.
type NoopHandler struct{}

func (NoopHandler) InterrogationHandler(asdu.Connect, *asdu.ASDU) error        { return nil }
func (NoopHandler) CounterInterrogationHandler(asdu.Connect, *asdu.ASDU) error { return nil }
func (NoopHandler) ReadHandler(asdu.Connect, *asdu.ASDU) error                 { return nil }
func (NoopHandler) TestCommandHandler(asdu.Connect, *asdu.ASDU) error          { return nil }
func (NoopHandler) ClockSyncHandler(asdu.Connect, *asdu.ASDU) error            { return nil }
func (NoopHandler) ResetProcessHandler(asdu.Connect, *asdu.ASDU) error         { return nil }
func (NoopHandler) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU) error     { return nil }
func (NoopHandler) ASDUHandler(asdu.Connect, *asdu.ASDU) error                 { return nil }

var _ Handler = NoopHandler{}
