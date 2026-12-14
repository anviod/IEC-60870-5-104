// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package slave

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	log "github.com/anviod/IEC-60870-5-104/helpers/log"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// protocol.TimeoutResolution is seconds according to companion standard 104,
// subclass 6.9, caption "Definition of time outs". However, then
// of a second make this system much more responsive i.c.w. S-frames.

// Slave the common server
type Slave struct {
	config    protocol.Config
	params    asdu.Params
	handler   Handler
	TLSConfig *tls.Config // 非空时 Start/StartContext/ListenAndServer 使用 TLS 监听
	// MaxConnections limits concurrent master sessions; 0 means unlimited.
	// Excess connections are accepted and immediately closed.
	MaxConnections int
	mux            sync.Mutex
	sessions       map[*SlaveSession]struct{}
	listen         net.Listener
	onConnection   func(asdu.Connect)
	connectionLost func(asdu.Connect)
	log.Logger
	wg        sync.WaitGroup
	configErr error // SetConfig 校验失败时记录，Start/Serve 时显式回报
	paramsErr error // SetParams 校验失败时记录，Start/Serve 时显式回报
}

// NewSlave new a server, default config and default asdu.ParamsWide params
func NewSlave(handler Handler) *Slave {
	return &Slave{
		config:   protocol.DefaultConfig(),
		params:   *asdu.ParamsWide,
		handler:  handler,
		sessions: make(map[*SlaveSession]struct{}),
		Logger:   log.NewLogger("slave server => "),
	}
}

// SetConfig applies cfg. An invalid config is NOT silently replaced by
// defaults: the config stays unchanged, the error is logged and returned by
// Start / StartContext / ServeContext.
func (sf *Slave) SetConfig(cfg protocol.Config) *Slave {
	if err := cfg.Valid(); err != nil {
		sf.configErr = fmt.Errorf("slave: invalid config: %w", err)
		sf.Error("%v", sf.configErr)
	} else {
		sf.config = cfg
		sf.configErr = nil
	}
	return sf
}

// SetParams applies p. An invalid params is NOT silently replaced by
// defaults: the params stay unchanged, the error is logged and returned by
// Start / StartContext / ServeContext.
func (sf *Slave) SetParams(p *asdu.Params) *Slave {
	if err := p.Valid(); err != nil {
		sf.paramsErr = fmt.Errorf("slave: invalid params: %w", err)
		sf.Error("%v", sf.paramsErr)
	} else {
		sf.params = *p
		sf.paramsErr = nil
	}
	return sf
}

// validationError returns the first recorded config/params validation error.
func (sf *Slave) validationError() error {
	if sf.configErr != nil {
		return sf.configErr
	}
	return sf.paramsErr
}

// Start binds addr asynchronously and starts the accept loop. Unlike
// ListenAndServer it reports bind errors to the caller, which is what the
// library caller needs during Connect.
func (sf *Slave) Start(addr string) error {
	return sf.StartContext(context.Background(), addr)
}

// StartContext binds addr and serves in the background until ctx is
// cancelled or Close is called. It returns an error immediately if a
// previous SetConfig/SetParams was invalid (no silent defaults). When
// TLSConfig is set the listener speaks TLS (IEC 62351 style transport
// security); note this alone does not constitute a full 62351 profile.
func (sf *Slave) StartContext(ctx context.Context, addr string) error {
	if err := sf.validationError(); err != nil {
		return err
	}
	ln, err := sf.bindListener(addr)
	if err != nil {
		return err
	}
	// Publish the listener before starting the accept goroutine so Addr() is
	// usable immediately (important when binding port 0 in tests).
	sf.mux.Lock()
	sf.listen = ln
	sf.mux.Unlock()
	go func() {
		_ = sf.ServeContext(ctx, ln)
	}()
	return nil
}

// bindListener binds addr, using TLS when TLSConfig is configured.
func (sf *Slave) bindListener(addr string) (net.Listener, error) {
	if sf.TLSConfig != nil {
		return tls.Listen("tcp", addr, sf.TLSConfig)
	}
	return net.Listen("tcp", addr)
}

// ListenAndServer is the legacy blocking entry point. Prefer Start for new code.
func (sf *Slave) ListenAndServer(addr string) {
	if err := sf.validationError(); err != nil {
		sf.Error("%v", err)
		return
	}
	ln, err := sf.bindListener(addr)
	if err != nil {
		sf.Error("slave listen failed, %v", err)
		return
	}
	if err := sf.Serve(ln); err != nil {
		sf.Error("slave stopped, %v", err)
	}
}

// Close close the server
func (sf *Slave) Close() error {
	var err error

	sf.mux.Lock()
	if sf.listen != nil {
		err = sf.listen.Close()
		sf.listen = nil
	}
	sf.mux.Unlock()
	sf.wg.Wait()
	return err
}

// ErrBroadcastPartial is returned by Send when at least one session failed to
// accept the ASDU (queue full or connection already closed). Use errors.Is to
// detect it.
var ErrBroadcastPartial = errors.New("slave: broadcast delivered to only some sessions")

// Send imp interface Connect. It broadcasts a clone of a to every attached
// session. Delivery semantics:
//   - no attached sessions: nil (nothing to deliver);
//   - all sessions accepted: nil;
//   - any session failed: error wrapping ErrBroadcastPartial with failed/total
//     counts — callers can rely on this to detect partial delivery instead of
//     silently assuming success.
func (sf *Slave) Send(a *asdu.ASDU) error {
	sf.mux.Lock()
	total := len(sf.sessions)
	failed := 0
	for k := range sf.sessions {
		if err := k.Send(a.Clone()); err != nil {
			failed++
			sf.Debug("broadcast to session failed: %v", err)
		}
	}
	sf.mux.Unlock()
	if failed > 0 {
		return fmt.Errorf("%w: %d/%d sessions failed", ErrBroadcastPartial, failed, total)
	}
	return nil
}

// Params imp interface Connect
func (sf *Slave) Params() *asdu.Params { return &sf.params }

// UnderlyingConn imp interface Connect
func (sf *Slave) UnderlyingConn() net.Conn { return nil }

// SetInfoObjTimeZone set info object time zone
func (sf *Slave) SetInfoObjTimeZone(zone *time.Location) {
	sf.params.InfoObjTimeZone = zone
}

// SetOnConnectionHandler set on connect handler
func (sf *Slave) SetOnConnectionHandler(f func(asdu.Connect)) {
	sf.onConnection = f
}

// SetConnectionLostHandler set connect lost handler
func (sf *Slave) SetConnectionLostHandler(f func(asdu.Connect)) {
	sf.connectionLost = f
}
