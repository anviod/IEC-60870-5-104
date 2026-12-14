// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package slave

import (
	"context"
	"crypto/tls"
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
	config         protocol.Config
	params         asdu.Params
	handler        Handler
	TLSConfig      *tls.Config
	mux            sync.Mutex
	sessions       map[*SlaveSession]struct{}
	listen         net.Listener
	onConnection   func(asdu.Connect)
	connectionLost func(asdu.Connect)
	log.Logger
	wg sync.WaitGroup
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

// SetConfig set config if config is valid it will use protocol.DefaultConfig()
func (sf *Slave) SetConfig(cfg protocol.Config) *Slave {
	if err := cfg.Valid(); err != nil {
		sf.config = protocol.DefaultConfig()
	} else {
		sf.config = cfg
	}
	return sf
}

// SetParams set asdu params if params is valid it will use asdu.ParamsWide
func (sf *Slave) SetParams(p *asdu.Params) *Slave {
	if err := p.Valid(); err != nil {
		sf.params = *asdu.ParamsWide
	} else {
		sf.params = *p
	}
	return sf
}

// Start binds addr asynchronously and starts the accept loop. Unlike
// ListenAndServer it reports bind errors to the caller, which is what the
// library caller needs during Connect.
func (sf *Slave) Start(addr string) error {
	return sf.StartContext(context.Background(), addr)
}

// StartContext binds addr and serves in the background until ctx is
// cancelled or Close is called.
func (sf *Slave) StartContext(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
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

// ListenAndServer is the legacy blocking entry point. Prefer Start for new code.
func (sf *Slave) ListenAndServer(addr string) {
	ln, err := net.Listen("tcp", addr)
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

// Send imp interface Connect
func (sf *Slave) Send(a *asdu.ASDU) error {
	sf.mux.Lock()
	for k := range sf.sessions {
		_ = k.Send(a.Clone())
	}
	sf.mux.Unlock()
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
