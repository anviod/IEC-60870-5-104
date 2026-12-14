// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Race-condition tests for the public API: buffer pool, slave sessions,
// and concurrent ASDU decode. Run with -race:
//
//	go test -race -count=1 -run TestRace ./...
package iec104_test

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/master"
	"github.com/anviod/IEC-60870-5-104/protocol"
	"github.com/anviod/IEC-60870-5-104/slave"
)

func TestRaceBufferPool(t *testing.T) {
	const workers = 16
	const rounds = 500
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				f := protocol.AcquireReceiveFrame()
				f.Data = f.Buffer[:6]
				protocol.ReleaseReceiveFrame(f)
			}
		}()
	}
	wg.Wait()
	for i := 0; i < 64; i++ {
		f := protocol.AcquireReceiveFrame()
		if len(f.Buffer) != protocol.APDUSizeMax {
			t.Fatalf("corrupted buffer length: %d", len(f.Buffer))
		}
		protocol.ReleaseReceiveFrame(f)
	}
}

type raceHandler struct{ slave.NoopHandler }

func (raceHandler) InterrogationHandler(c asdu.Connect, _ *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	if qoi != asdu.QOIStation {
		return nil
	}
	return asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, 1,
		asdu.MeasuredValueNormalInfo{Ioa: 1, Value: asdu.Normalize(8192), Qds: asdu.QDSGood})
}

func TestRaceSlaveSessions(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	srv := slave.NewSlave(raceHandler{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const clients = 8
	var wg sync.WaitGroup
	var connected atomic.Int64

	for i := 0; i < clients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			opt := master.NewOption().
				SetAutoReconnect(false).
				SetConfig(protocol.Config{
					ConnectTimeout0:   3 * time.Second,
					SendUnAckTimeout1: 10 * time.Second,
					RecvUnAckTimeout2: 5 * time.Second,
				})
			serverAddr := "tcp://" + host + ":" + strconv.Itoa(port)
			if err := opt.AddRemoteServer(serverAddr); err != nil {
				return
			}
			m := master.NewMaster(&masterNoop{}, opt)
			m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })
			connCtx, c := context.WithTimeout(ctx, 6*time.Second)
			defer c()
			if err := m.Start(); err != nil {
				return
			}
			defer m.Close()
			for !m.IsConnected() || !m.IsActive() {
				select {
				case <-connCtx.Done():
					return
				case <-time.After(10 * time.Millisecond):
				}
			}
			connected.Add(1)
			time.Sleep(200 * time.Millisecond)
		}()
	}

	go func() {
		for i := 0; i < 50; i++ {
			select {
			case <-ctx.Done():
				return
			default:
			}
			a := asdu.NewASDU(srv.Params(), asdu.Identifier{
				Type:       asdu.M_SP_NA_1,
				Variable:   asdu.VariableStruct{Number: 1},
				Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
				CommonAddr: 1,
			})
			a.AppendInfoObjAddr(1)
			a.AppendBytes(0x01)
			_ = srv.Send(a)
			time.Sleep(50 * time.Millisecond)
		}
	}()
	wg.Wait()
	_ = srv.Close()
	<-done
}

type masterNoop struct{ master.NoopHandler }

func TestRaceSlaveSpecialState(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	srv := slave.NewSlave(raceHandler{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	const rounds = 10
	for i := 0; i < rounds; i++ {
		opt := master.NewOption().
			SetAutoReconnect(false).
			SetConfig(protocol.Config{
				ConnectTimeout0:   2 * time.Second,
				SendUnAckTimeout1: 5 * time.Second,
				RecvUnAckTimeout2: 3 * time.Second,
			})
		serverAddr := "tcp://" + host + ":" + strconv.Itoa(port)
		if err := opt.AddRemoteServer(serverAddr); err != nil {
			t.Fatal(err)
		}
		m := master.NewMaster(&masterNoop{}, opt)
		m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })

		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		if err := m.Start(); err != nil {
			cancel()
			t.Fatalf("round %d start: %v", i, err)
		}
		for !m.IsConnected() || !m.IsActive() {
			select {
			case <-ctx.Done():
				cancel()
				m.Close()
				t.Fatalf("round %d: connect timeout", i)
			case <-time.After(10 * time.Millisecond):
			}
		}
		cancel()
		m.Close()
		time.Sleep(50 * time.Millisecond)
	}
	_ = srv.Close()
	<-done
}
