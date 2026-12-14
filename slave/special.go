// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package slave

import (
	"context"
	"errors"
	"math/rand"
	"sync/atomic"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	log "github.com/anviod/IEC-60870-5-104/helpers/log"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// SlaveSpecial server special interface
type SlaveSpecial interface {
	asdu.Connect

	IsConnected() bool
	IsClosed() bool
	Start() error
	Close() error

	SetOnConnectHandler(f func(c asdu.Connect))
	SetConnectionLostHandler(f func(c asdu.Connect))

	LogMode(enable bool)
	SetLogProvider(p log.LogProvider)
}

type slaveSpec struct {
	SlaveSession
	option      DialOption
	closeCancel context.CancelFunc
	closeDone   chan struct{} // closed when the dial loop has fully exited
}

// NewSlaveSpecial new special server
func NewSlaveSpecial(handler Handler, o *DialOption) SlaveSpecial {
	return &slaveSpec{
		SlaveSession: SlaveSession{
			config:  &o.config,
			params:  &o.params,
			handler: handler,

			rcvASDU:  make(chan receivedASDU, 1024),
			sendASDU: make(chan []byte, 1024),
			rcvRaw:   make(chan *protocol.ReceiveFrame, 1024),
			sendRaw:  make(chan []byte, 1024), // may not block!

			Logger: log.NewLogger("slave slaveSpec => "),
		},
		option: *o,
	}
}

// SetOnConnectHandler set on connect handler
func (sf *slaveSpec) SetOnConnectHandler(f func(conn asdu.Connect)) {
	sf.onConnection = f
}

// SetConnectionLostHandler set connection lost handler
func (sf *slaveSpec) SetConnectionLostHandler(f func(c asdu.Connect)) {
	sf.connectionLost = f
}

// Start start the server,and return quickly,if it nil,the server will protocol.StateDisconnected background,other failed.
// It returns an error immediately if a previous DialOption.SetConfig was invalid.
func (sf *slaveSpec) Start() error {
	if sf.option.server == nil {
		return errors.New("empty remote server")
	}
	if sf.option.configErr != nil {
		return sf.option.configErr
	}
	if sf.option.paramsErr != nil {
		return sf.option.paramsErr
	}

	go sf.running()
	return nil
}

// 增加重连间隔
func (sf *slaveSpec) running() {
	var ctx context.Context

	sf.rwMux.Lock()
	if !atomic.CompareAndSwapUint32(&sf.status, protocol.StateInitial, protocol.StateDisconnected) {
		sf.rwMux.Unlock()
		return
	}
	ctx, sf.closeCancel = context.WithCancel(context.Background())
	done := make(chan struct{})
	sf.closeDone = done
	sf.rwMux.Unlock()
	defer func() {
		sf.setConnectStatus(protocol.StateInitial)
		close(done)
	}()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		sf.Debug("connecting server %+v", sf.option.server)
		conn, err := protocol.OpenConnection(sf.option.server, sf.option.TLSConfig, sf.config.ConnectTimeout0)
		if err != nil {
			sf.Error("connect failed, %v", err)
			if !sf.option.autoReconnect {
				return
			}
			// cancellable reconnect backoff so Close() is prompt
			timer := time.NewTimer(sf.option.reconnectInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		sf.Debug("connect success")
		sf.conn = conn
		sf.run(ctx)
		sf.Debug("protocol.StateDisconnected server %+v", sf.option.server)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Millisecond * time.Duration(500+rand.Intn(500))):
			// 随机500ms-1s的重试，避免快速重试造成服务器许多无效连接
		}
	}
}

func (sf *slaveSpec) IsClosed() bool {
	return sf.connectStatus() == protocol.StateInitial
}

// Close cancels the dial loop and waits until it has fully exited (including
// any session teardown). Do not call Close from inside the connection
// callbacks (onConnect/onConnectionLost) — that would deadlock.
func (sf *slaveSpec) Close() error {
	sf.rwMux.Lock()
	if sf.closeCancel != nil {
		sf.closeCancel()
	}
	done := sf.closeDone
	sf.rwMux.Unlock()
	if done != nil {
		<-done
	}
	return nil
}
