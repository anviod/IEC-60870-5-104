package slave

import (
	"context"
	"errors"
	"net"

	"github.com/anviod/IEC-60870-5-104/protocol"
)

// Serve accepts master sessions on an already-bound listener. It blocks until
// the listener is closed. Start is a convenience wrapper that binds first and
// runs Serve in the background.
func (sf *Slave) Serve(listener net.Listener) error {
	return sf.ServeContext(context.Background(), listener)
}

// ServeContext accepts master sessions until the listener is closed or ctx is
// cancelled. Cancelling ctx also closes the listener and all active sessions.
func (sf *Slave) ServeContext(ctx context.Context, listener net.Listener) error {
	if ctx == nil {
		return errors.New("nil context")
	}
	if listener == nil {
		return errors.New("nil listener")
	}
	if sf.configErr != nil {
		return sf.configErr
	}
	if sf.paramsErr != nil {
		return sf.paramsErr
	}
	sf.mux.Lock()
	sf.listen = listener
	sf.mux.Unlock()

	ctx, cancel := context.WithCancel(ctx)
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()
	defer func() {
		cancel()
		_ = sf.Close()
		sf.Debug("slave stopped")
	}()
	sf.Debug("slave started on %s", listener.Addr())

	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}

		// enforce the concurrent-session limit: accept then close, so the
		// master sees an immediate EOF instead of a hanging connect.
		if sf.MaxConnections > 0 && sf.Connections() >= sf.MaxConnections {
			sf.Warn("max connections (%d) reached, rejecting %s",
				sf.MaxConnections, conn.RemoteAddr())
			_ = conn.Close()
			continue
		}

		sf.wg.Add(1)
		go func() {
			sess := &SlaveSession{
				config:   &sf.config,
				params:   &sf.params,
				handler:  sf.handler,
				conn:     conn,
				rcvASDU:  make(chan receivedASDU, protocol.ChannelCapacity(sf.config.RecvUnAckLimitW, 4)),
				sendASDU: make(chan []byte, protocol.ChannelCapacity(sf.config.SendUnAckLimitK, 4)),
				rcvRaw:   make(chan *protocol.ReceiveFrame, protocol.ChannelCapacity(sf.config.RecvUnAckLimitW, 5)),
				sendRaw:  make(chan []byte, protocol.ChannelCapacity(sf.config.SendUnAckLimitK, 5)), // may not block!

				onConnection:   sf.onConnection,
				connectionLost: sf.connectionLost,
				Logger:         sf.Logger,
			}
			sf.mux.Lock()
			sf.sessions[sess] = struct{}{}
			sf.mux.Unlock()
			sess.run(ctx)
			sf.mux.Lock()
			delete(sf.sessions, sess)
			sf.mux.Unlock()
			sf.wg.Done()
		}()
	}
}

// Connections returns the number of currently attached master sessions.
func (sf *Slave) Connections() int {
	sf.mux.Lock()
	defer sf.mux.Unlock()
	return len(sf.sessions)
}

// IsListening reports whether the listener is still installed.
func (sf *Slave) IsListening() bool {
	sf.mux.Lock()
	defer sf.mux.Unlock()
	return sf.listen != nil
}

// Addr returns the bound address, useful when listening on port 0 in tests.
func (sf *Slave) Addr() string {
	sf.mux.Lock()
	defer sf.mux.Unlock()
	if sf.listen == nil {
		return ""
	}
	return sf.listen.Addr().String()
}
