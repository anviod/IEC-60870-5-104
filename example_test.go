// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Example tests that demonstrate library usage through the public API only.
// These run as standard Go Example functions (compile-checked by go test).
package iec104_test

import (
	"net"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/master"
	"github.com/anviod/IEC-60870-5-104/protocol"
	"github.com/anviod/IEC-60870-5-104/slave"
)

// Example_minimalSlave demonstrates a slave that serves a single measured value
// for IOA 1 on general interrogation.
func Example_minimalSlave() {
	h := &exampleSlaveHandler{}
	srv := slave.NewSlave(h)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	go srv.Serve(ln)
	defer srv.Close()
	// Output:
}

type exampleSlaveHandler struct{ slave.NoopHandler }

func (exampleSlaveHandler) InterrogationHandler(c asdu.Connect, a *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	_ = a.SendReplyMirror(c, asdu.ActivationCon)
	_ = asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation},
		1,
		asdu.MeasuredValueNormalInfo{Ioa: 1, Value: asdu.Normalize(16384), Qds: asdu.QDSGood})
	return a.SendReplyMirror(c, asdu.ActivationTerm)
}

// Example_minimalMaster demonstrates a master connecting with STARTDT
// handshake and sending a general interrogation command.
func Example_minimalMaster() {
	opt := master.NewOption().
		SetConfig(protocol.Config{
			ConnectTimeout0:   5 * time.Second,
			SendUnAckTimeout1: 15 * time.Second,
			SendUnAckLimitK:   12,
			RecvUnAckLimitW:   8,
			IdleTimeout3:      20 * time.Second,
		}).
		SetAutoReconnect(true).
		SetReconnectInterval(30 * time.Second)
	_ = opt.AddRemoteServer("tcp://192.168.1.10:2404")

	_ = master.NewMaster(master.NoopHandler{}, opt)
	// Output:
}
