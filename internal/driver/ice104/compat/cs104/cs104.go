// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Package cs104 is a source-compatibility shim for github.com/thinkgos/go-iecp5/cs104.
// New code should import master, slave and protocol directly.
//
// 中文说明：compat/cs104 为旧代码提供 cs104 包名兼容层，新代码请直接使用
// master / slave / protocol 三个角色清晰的包。
package cs104

import (
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/master"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/slave"
)

type (
	// Client is the old name of master.Master.
	Client = master.Master
	// ClientOption is the old name of master.Option.
	ClientOption = master.Option
	// ClientHandlerInterface is the old name of master.Handler.
	ClientHandlerInterface = master.Handler

	// Server is the old name of slave.Slave.
	Server = slave.Slave
	// SrvSession is the old name of slave.SlaveSession.
	SrvSession = slave.SlaveSession
	// ServerSpecial is the old name of slave.SlaveSpecial.
	ServerSpecial = slave.SlaveSpecial
	// ServerHandlerInterface is the old name of slave.Handler.
	ServerHandlerInterface = slave.Handler
	// DialOption configures the special (dial-out) slave mode.
	DialOption = slave.DialOption

	// Config is the old name of protocol.Config.
	Config = protocol.Config
	// APCI is the old name of protocol.APCI.
	APCI = protocol.APCI
	// IAPCI is the old name of protocol.IAPCI.
	IAPCI = protocol.IAPCI
	// SAPCI is the old name of protocol.SAPCI.
	SAPCI = protocol.SAPCI
	// UAPCI is the old name of protocol.UAPCI.
	UAPCI = protocol.UAPCI
)

const (
	Port        = protocol.Port
	PortSecure  = protocol.PortSecure
	APDUSizeMax = protocol.APDUSizeMax

	ConnectTimeout0Min   = protocol.ConnectTimeout0Min
	ConnectTimeout0Max   = protocol.ConnectTimeout0Max
	SendUnAckTimeout1Min = protocol.SendUnAckTimeout1Min
	SendUnAckTimeout1Max = protocol.SendUnAckTimeout1Max
	RecvUnAckTimeout2Min = protocol.RecvUnAckTimeout2Min
	RecvUnAckTimeout2Max = protocol.RecvUnAckTimeout2Max
	IdleTimeout3Min      = protocol.IdleTimeout3Min
	IdleTimeout3Max      = protocol.IdleTimeout3Max
	SendUnAckLimitKMin   = protocol.SendUnAckLimitKMin
	SendUnAckLimitKMax   = protocol.SendUnAckLimitKMax
	RecvUnAckLimitWMin   = protocol.RecvUnAckLimitWMin
	RecvUnAckLimitWMax   = protocol.RecvUnAckLimitWMax
)

var DefaultReconnectInterval = protocol.DefaultReconnectInterval

func NewClient(h master.Handler, o *master.Option) *master.Master { return master.NewMaster(h, o) }
func NewOption() *master.Option                                   { return master.NewOption() }

func NewServer(h slave.Handler) *slave.Slave { return slave.NewSlave(h) }

// NewServerSpecial configures the dial-out slave mode. Use NewDialOption to
// build o; the old master.Option is intentionally not accepted here because
// the two roles now have independent option types.
func NewServerSpecial(h slave.Handler, o *slave.DialOption) slave.SlaveSpecial {
	return slave.NewSlaveSpecial(h, o)
}
func NewDialOption() *slave.DialOption { return slave.NewDialOption() }

func DefaultConfig() protocol.Config { return protocol.DefaultConfig() }

// NewIFrame / NewSFrame / NewUFrame / ParseAPDU are exported from protocol.
var (
	NewIFrame = protocol.NewIFrame
	NewSFrame = protocol.NewSFrame
	NewUFrame = protocol.NewUFrame
	ParseAPDU = protocol.ParseAPDU
)

// keep time imported for callers that compare timeouts against time.Duration.
var _ = time.Second
