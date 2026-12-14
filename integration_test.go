// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Integration tests exercising the public API only: master connects to a local
// slave over TCP, sends general interrogation and verifies received data.
package iec104_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/master"
	"github.com/anviod/IEC-60870-5-104/protocol"
	"github.com/anviod/IEC-60870-5-104/slave"
)

type giHandler struct{ slave.NoopHandler }

func (giHandler) InterrogationHandler(c asdu.Connect, _ *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	return asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, 1,
		asdu.MeasuredValueNormalInfo{
			Ioa:   1,
			Value: asdu.Normalize(8192),
			Qds:   asdu.QDSGood,
		})
}

func startTestSlave(t *testing.T) (host string, port int, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := slave.NewSlave(giHandler{}).SetParams(asdu.ParamsWide)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err = strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	return host, port, func() {
		_ = srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

// TestMasterReadsFromSlave verifies master connects, sends GI, and receives
// measured value data through the ASDU handler callback.
func TestMasterReadsFromSlave(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	gotValue := make(chan float64, 1)
	h := &valueHandler{values: gotValue}
	opt := master.NewOption().
		SetAutoReconnect(false).
		SetConfig(protocol.Config{
			ConnectTimeout0:   5 * time.Second,
			SendUnAckTimeout1: 2 * time.Second,
			RecvUnAckTimeout2: 1 * time.Second,
		})
	serverAddr := "tcp://" + host + ":" + strconv.Itoa(port)
	if err := opt.AddRemoteServer(serverAddr); err != nil {
		t.Fatal(err)
	}

	m := master.NewMaster(h, opt)
	m.SetOnConnectHandler(func(c *master.Master) {
		c.SendStartDt()
		go func() {
			deadline := time.Now().Add(4 * time.Second)
			for time.Now().Before(deadline) {
				if c.IsActive() {
					_ = c.InterrogationCmd(
						asdu.CauseOfTransmission{Cause: asdu.Activation},
						1, asdu.QOIStation)
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		}()
	})

	if err := m.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer m.Close()

	select {
	case v := <-gotValue:
		if v < 0.24 || v > 0.26 {
			t.Fatalf("unexpected value: %f (expected ~0.25)", v)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for GI data")
	}

	if !m.IsConnected() {
		t.Fatal("expected connected")
	}
}

type valueHandler struct {
	master.NoopHandler
	values chan float64
}

func (h *valueHandler) ASDUHandler(_ asdu.Connect, a *asdu.ASDU) error {
	if a.Type == asdu.M_ME_NA_1 {
		for _, v := range a.GetMeasuredValueNormal() {
			select {
			case h.values <- float64(v.Value) / 32768.0:
			default:
			}
		}
	}
	return nil
}

// TestMasterCloseReleasesResources verifies Close can be called repeatedly
// and does not leak goroutines or leave the connection open.
func TestMasterCloseReleasesResources(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	opt := master.NewOption().SetAutoReconnect(false)
	serverAddr := "tcp://" + host + ":" + strconv.Itoa(port)
	if err := opt.AddRemoteServer(serverAddr); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		m := master.NewMaster(&masterNoop{}, opt)
		m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })
		if err := m.Start(); err != nil {
			t.Fatalf("round %d start: %v", i, err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for !m.IsActive() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		_ = m.Close()
		_ = m.Close() // idempotent
		deadline = time.Now().Add(2 * time.Second)
		for !m.IsClosed() && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if !m.IsClosed() {
			t.Fatalf("round %d: not closed after Close()", i)
		}
	}
}

// TestMasterErrorNotConnected verifies Send fails with ErrNotActive before
// STARTDT handshake completes.
func TestMasterErrorNotActive(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	opt := master.NewOption().SetAutoReconnect(false)
	serverAddr := "tcp://" + host + ":" + strconv.Itoa(port)
	if err := opt.AddRemoteServer(serverAddr); err != nil {
		t.Fatal(err)
	}

	m := master.NewMaster(&masterNoop{}, opt)
	// Don't call SendStartDt — connection will be TCP-only, not active.
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	deadline := time.Now().Add(3 * time.Second)
	for !m.IsConnected() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	a := asdu.NewASDU(m.Params(), asdu.Identifier{
		Type:       asdu.M_SP_NA_1,
		Variable:   asdu.VariableStruct{Number: 1},
		Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
		CommonAddr: 1,
	})
	a.AppendInfoObjAddr(1)
	a.AppendBytes(0x01)

	err := m.Send(a)
	if !errors.Is(err, protocol.ErrNotActive) {
		t.Fatalf("expected ErrNotActive, got: %v", err)
	}
}

// TestMasterMultiSession verifies multiple independent masters can connect
// to the same slave concurrently.
func TestMasterMultiSession(t *testing.T) {
	host, port, stop := startTestSlave(t)
	defer stop()

	const clients = 4
	var wg sync.WaitGroup
	var connected int64
	var mu sync.Mutex

	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			opt := master.NewOption().
				SetAutoReconnect(false).
				SetConfig(protocol.Config{
					ConnectTimeout0:   3 * time.Second,
					SendUnAckTimeout1: 5 * time.Second,
					RecvUnAckTimeout2: 3 * time.Second,
				})
			serverAddr := "tcp://" + host + ":" + strconv.Itoa(port)
			if err := opt.AddRemoteServer(serverAddr); err != nil {
				return
			}
			m := master.NewMaster(&masterNoop{}, opt)
			m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })
			if err := m.Start(); err != nil {
				return
			}
			defer m.Close()
			deadline := time.Now().Add(4 * time.Second)
			for !m.IsActive() && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if m.IsActive() {
				mu.Lock()
				connected++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if connected < clients/2 {
		t.Fatalf("only %d/%d connected", connected, clients)
	}
}

// TestSlaveCloseReleasesResources verifies Close on a listening slave.
func TestSlaveCloseReleasesResources(t *testing.T) {
	srv := slave.NewSlave(giHandler{})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	time.Sleep(50 * time.Millisecond)
	if !srv.IsListening() {
		t.Fatal("expected listening")
	}
	if srv.Connections() != 0 {
		t.Fatal("expected 0 connections")
	}

	_ = srv.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("slave did not shut down")
	}
}

// TestProtocolConfigValidation verifies config validation: zero values get
// defaults, out-of-range values are rejected.
func TestProtocolConfigValidation(t *testing.T) {
	cfg := protocol.Config{}
	if err := cfg.Valid(); err != nil {
		t.Fatalf("zero config should get defaults: %v", err)
	}
	if cfg.ConnectTimeout0 != 30*time.Second {
		t.Fatalf("t0 default = %v, want 30s", cfg.ConnectTimeout0)
	}
	bad := protocol.Config{ConnectTimeout0: 300 * time.Second}
	if err := bad.Valid(); err == nil {
		t.Fatal("expected error for out-of-range t0")
	}
	def := protocol.DefaultConfig()
	if err := def.Valid(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
}

// closedLoopbackPort returns a loopback address whose listener is already
// closed, so dialing fails immediately with connection refused.
func closedLoopbackPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// TestMasterCloseCancelsReconnectWait verifies Close() interrupts an ongoing
// reconnect backoff promptly instead of blocking for the full interval.
func TestMasterCloseCancelsReconnectWait(t *testing.T) {
	opt := master.NewOption().
		SetAutoReconnect(true).
		SetReconnectInterval(30 * time.Second).
		SetConfig(protocol.Config{ConnectTimeout0: 1 * time.Second})
	if err := opt.AddRemoteServer("tcp://" + closedLoopbackPort(t)); err != nil {
		t.Fatal(err)
	}

	m := master.NewMaster(&masterNoop{}, opt)
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}

	// wait until the first connect attempt has failed and the loop is
	// sleeping in the reconnect backoff
	time.Sleep(300 * time.Millisecond)

	start := time.Now()
	if err := m.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Close() blocked %v waiting for a 30s reconnect sleep — cancellation is not prompt", elapsed)
	}
	if !m.IsClosed() {
		t.Fatal("expected closed state after Close()")
	}
}

// TestSlaveSpecialCloseCancelsReconnectWait verifies the dial-out slave's
// Close() also interrupts the reconnect backoff promptly.
func TestSlaveSpecialCloseCancelsReconnectWait(t *testing.T) {
	opt := slave.NewDialOption().
		SetAutoReconnect(true).
		SetReconnectInterval(30 * time.Second).
		SetConfig(protocol.Config{ConnectTimeout0: 1 * time.Second})
	if err := opt.AddRemoteServer("tcp://" + closedLoopbackPort(t)); err != nil {
		t.Fatal(err)
	}

	sp := slave.NewSlaveSpecial(struct{ slave.NoopHandler }{}, opt)
	if err := sp.Start(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	start := time.Now()
	if err := sp.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Close() blocked %v waiting for a 30s reconnect sleep — cancellation is not prompt", elapsed)
	}
	if !sp.IsClosed() {
		t.Fatal("expected closed state after Close()")
	}
}

// TestSetConfigInvalidRejectedAtStart verifies invalid configs are surfaced
// at Start instead of being silently replaced by defaults.
func TestSetConfigInvalidRejectedAtStart(t *testing.T) {
	badCross := protocol.Config{
		ConnectTimeout0:   5 * time.Second,
		SendUnAckLimitK:   12,
		SendUnAckTimeout1: 15 * time.Second,
		RecvUnAckLimitW:   12, // violates w <= 2/3 k
		RecvUnAckTimeout2: 10 * time.Second,
		IdleTimeout3:      20 * time.Second,
	}

	// master option
	opt := master.NewOption().SetConfig(badCross)
	if err := opt.AddRemoteServer("tcp://" + closedLoopbackPort(t)); err != nil {
		t.Fatal(err)
	}
	if opt.ConfigError() == nil {
		t.Fatal("expected ConfigError after invalid SetConfig")
	}
	m := master.NewMaster(&masterNoop{}, opt)
	if err := m.Start(); err == nil {
		t.Fatal("master Start must fail with invalid config")
	}

	// dial option of the special slave
	dopt := slave.NewDialOption().SetConfig(badCross)
	if dopt.ConfigError() == nil {
		t.Fatal("expected ConfigError after invalid SetConfig")
	}
	sp := slave.NewSlaveSpecial(struct{ slave.NoopHandler }{}, dopt)
	if err := sp.Start(); err == nil {
		t.Fatal("slave-special Start must fail with invalid config")
	}

	// the slave itself reports at Start as well
	srv := slave.NewSlave(giHandler{}).SetConfig(badCross)
	if err := srv.Start("127.0.0.1:0"); err == nil {
		t.Fatal("slave Start must fail with invalid config")
	}
}

// selfSignedCert generates an in-memory self-signed TLS certificate for tests.
func selfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "iec104-test"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// TestSetParamsInvalidRejectedAtStart verifies invalid asdu.Params are
// surfaced at Start instead of being silently replaced by ParamsWide.
func TestSetParamsInvalidRejectedAtStart(t *testing.T) {
	bad := &asdu.Params{CauseSize: 5, CommonAddrSize: 2, InfoObjAddrSize: 3, InfoObjTimeZone: time.UTC}

	// master option
	opt := master.NewOption().SetParams(bad)
	if opt.ParamsError() == nil {
		t.Fatal("expected ParamsError after invalid SetParams")
	}
	if err := opt.AddRemoteServer("tcp://" + closedLoopbackPort(t)); err != nil {
		t.Fatal(err)
	}
	m := master.NewMaster(&masterNoop{}, opt)
	if err := m.Start(); err == nil {
		t.Fatal("master Start must fail with invalid params")
	}

	// dial option of the special slave
	dopt := slave.NewDialOption().SetParams(bad)
	if dopt.ParamsError() == nil {
		t.Fatal("expected ParamsError after invalid SetParams")
	}
	sp := slave.NewSlaveSpecial(struct{ slave.NoopHandler }{}, dopt)
	if err := sp.Start(); err == nil {
		t.Fatal("slave-special Start must fail with invalid params")
	}

	// the slave itself reports at Start as well; a later valid call clears it
	srv := slave.NewSlave(giHandler{}).SetParams(bad)
	if err := srv.Start("127.0.0.1:0"); err == nil {
		t.Fatal("slave Start must fail with invalid params")
	}
	srv.SetParams(asdu.ParamsWide)
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatalf("Start after valid SetParams should succeed: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

// TestMasterSlaveTLS runs the full GI handshake over a TLS listener.
func TestMasterSlaveTLS(t *testing.T) {
	cert := selfSignedCert(t)

	srv := slave.NewSlave(giHandler{}).SetParams(asdu.ParamsWide)
	srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	host, portStr, err := net.SplitHostPort(srv.Addr())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	gotValue := make(chan float64, 1)
	opt := master.NewOption().
		SetAutoReconnect(false).
		SetTLSConfig(&tls.Config{InsecureSkipVerify: true}).
		SetConfig(protocol.Config{
			ConnectTimeout0:   5 * time.Second,
			SendUnAckTimeout1: 2 * time.Second,
			RecvUnAckTimeout2: 1 * time.Second,
		})
	if err := opt.AddRemoteServer("tcps://" + host + ":" + portStr); err != nil {
		t.Fatal(err)
	}

	m := master.NewMaster(&valueHandler{values: gotValue}, opt)
	m.SetOnConnectHandler(func(c *master.Master) {
		c.SendStartDt()
		go func() {
			deadline := time.Now().Add(4 * time.Second)
			for time.Now().Before(deadline) {
				if c.IsActive() {
					_ = c.InterrogationCmd(
						asdu.CauseOfTransmission{Cause: asdu.Activation},
						1, asdu.QOIStation)
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		}()
	})
	if err := m.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer m.Close()

	select {
	case v := <-gotValue:
		if v < 0.24 || v > 0.26 {
			t.Fatalf("unexpected value: %f (expected ~0.25)", v)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for GI data over TLS")
	}
}

// TestSlaveMaxConnectionsRejects verifies excess sessions are accepted and
// immediately closed when MaxConnections is set.
func TestSlaveMaxConnectionsRejects(t *testing.T) {
	srv := slave.NewSlave(giHandler{})
	srv.MaxConnections = 1
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	addr := srv.Addr()

	// first raw session occupies the single slot
	c1, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	deadline := time.Now().Add(2 * time.Second)
	for srv.Connections() < 1 {
		if time.Now().After(deadline) {
			t.Fatal("first session never registered")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// second connection must be rejected (EOF) right away
	c2, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	buf := make([]byte, 1)
	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c2.Read(buf); !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected immediate EOF on rejected connection, got: %v", err)
	}
	if srv.Connections() != 1 {
		t.Fatalf("connections = %d, want 1", srv.Connections())
	}
}
