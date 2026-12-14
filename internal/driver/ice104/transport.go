package ice104

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/master"
)

// transportHandler feeds decoded ASDUs into the transport cache. It implements
// master.Handler, the callback interface of the IEC 104 master role.
type transportHandler struct {
	decoder  *ICE104Decoder
	onPoint  func(cachedPoint)
	onGIDone func()
}

func (h *transportHandler) onASDU(_ asdu.Connect, a *asdu.ASDU) error {
	for _, cp := range h.decoder.DecodeASDU(a) {
		h.onPoint(cp)
	}
	return nil
}

func (h *transportHandler) InterrogationHandler(c asdu.Connect, a *asdu.ASDU) error {
	if a.Coa.Cause == asdu.ActivationTerm {
		h.onGIDone()
	}
	return nil
}
func (h *transportHandler) CounterInterrogationHandler(asdu.Connect, *asdu.ASDU) error { return nil }
func (h *transportHandler) ReadHandler(asdu.Connect, *asdu.ASDU) error                 { return nil }
func (h *transportHandler) TestCommandHandler(asdu.Connect, *asdu.ASDU) error          { return nil }
func (h *transportHandler) ClockSyncHandler(asdu.Connect, *asdu.ASDU) error            { return nil }
func (h *transportHandler) ResetProcessHandler(asdu.Connect, *asdu.ASDU) error         { return nil }
func (h *transportHandler) DelayAcquisitionHandler(asdu.Connect, *asdu.ASDU) error     { return nil }
func (h *transportHandler) ASDUHandler(c asdu.Connect, a *asdu.ASDU) error {
	return h.onASDU(c, a)
}

// ICE104Transport owns the TCP link and the shadow value cache. It is built on
// the master role of the protocol stack so U/S/I-frame handling, k/w flow
// control and t0..t3 timers come from the same implementation used by simulators.
type ICE104Transport struct {
	cfg     deviceConfig
	decoder *ICE104Decoder
	handler *transportHandler
	master  *master.Master

	connectMu          sync.Mutex
	connected          atomic.Bool
	reconnectCount     atomic.Int64
	connectTime        time.Time
	lastDisconnectTime time.Time
	localAddr          string
	remoteAddr         string

	cacheMu sync.RWMutex
	cache   map[string]cachedPoint

	giMu   sync.Mutex
	giDone chan struct{}
}

func NewICE104Transport(cfg map[string]any) *ICE104Transport {
	c := parseDeviceConfig(cfg)
	t := &ICE104Transport{
		cfg:        c,
		decoder:    NewICE104Decoder(),
		cache:      make(map[string]cachedPoint),
		remoteAddr: c.remoteAddr(),
	}
	t.handler = &transportHandler{
		decoder:  t.decoder,
		onPoint:  t.store,
		onGIDone: t.signalGIDone,
	}
	return t
}

// Connect establishes a TCP connection and waits for STARTDT confirmation
// using the device defaults. Use ConnectWithOptions to tune one call.
func (t *ICE104Transport) Connect(ctx context.Context) error {
	return t.ConnectWithOptions(ctx, ConnectOptions{})
}

// ConnectWithOptions establishes a TCP connection and waits for STARTDT
// confirmation. A zero-value Options selects the device defaults.
func (t *ICE104Transport) ConnectWithOptions(ctx context.Context, opts ConnectOptions) error {
	t.connectMu.Lock()
	defer t.connectMu.Unlock()
	if t.connected.Load() {
		return nil
	}
	if t.cfg.T0 <= 0 {
		return fmt.Errorf("ice104 invalid t0: %s", t.cfg.T0)
	}

	opt := master.NewOption().
		SetConfig(t.cfg.protocolConfig()).
		SetAutoReconnect(false).
		SetReconnectInterval(t.cfg.RetryInterval)
	if err := opt.AddRemoteServer(t.cfg.remoteAddr()); err != nil {
		return fmt.Errorf("ice104 remote address: %w", err)
	}

	m := master.NewMaster(t.handler, opt)
	m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })
	m.SetConnectionLostHandler(func(_ *master.Master) { t.markLinkLost() })
	t.master = m
	if err := m.Start(); err != nil {
		return fmt.Errorf("ice104 start: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, opts.getTimeout(t.cfg.T0))
	defer cancel()
	poll := time.NewTicker(opts.getPollInterval())
	defer poll.Stop()
	for {
		if m.IsConnected() && m.IsActive() {
			break
		}
		select {
		case <-waitCtx.Done():
			_ = m.Close()
			return fmt.Errorf("ice104 connect %s: %w", t.cfg.remoteAddr(), waitCtx.Err())
		case <-poll.C:
		}
	}

	t.connected.Store(true)
	t.connectTime = time.Now()
	t.reconnectCount.Add(1)
	t.remoteAddr = t.cfg.remoteAddr()
	if conn := m.UnderlyingConn(); conn != nil {
		t.localAddr = conn.LocalAddr().String()
		if remote := conn.RemoteAddr().String(); remote != "" {
			t.remoteAddr = remote
		}
	}
	return nil
}

// Disconnect closes the link and clears the shadow cache.
func (t *ICE104Transport) Disconnect() error {
	t.connectMu.Lock()
	defer t.connectMu.Unlock()
	if t.master != nil {
		if t.master.IsActive() {
			t.master.SendStopDt()
		}
		_ = t.master.Close()
	}
	t.connected.Store(false)
	t.lastDisconnectTime = time.Now()
	t.cancelGI()
	t.cacheMu.Lock()
	t.cache = make(map[string]cachedPoint)
	t.cacheMu.Unlock()
	return nil
}

func (t *ICE104Transport) IsConnected() bool { return t.connected.Load() }

func (t *ICE104Transport) markLinkLost() {
	t.connected.Store(false)
	t.cancelGI()
}

func (t *ICE104Transport) store(cp cachedPoint) {
	t.cacheMu.Lock()
	t.cache[t.decoder.PointKey(cp.TypeID, cp.IOA)] = cp
	t.cacheMu.Unlock()
}

func (t *ICE104Transport) GetCached(key string) (cachedPoint, bool) {
	t.cacheMu.RLock()
	defer t.cacheMu.RUnlock()
	cp, ok := t.cache[key]
	return cp, ok
}

func (t *ICE104Transport) GetConnectionMetrics() (connectionSeconds int64, reconnectCount int64, localAddr string, remoteAddr string, lastDisconnectTime time.Time) {
	if !t.connectTime.IsZero() && t.connected.Load() {
		connectionSeconds = int64(time.Since(t.connectTime).Seconds())
	}
	return connectionSeconds, t.reconnectCount.Load(), t.localAddr, t.remoteAddr, t.lastDisconnectTime
}

// Master exposes the underlying master role for command helpers in scheduler.go.
func (t *ICE104Transport) Master() *master.Master { return t.master }

// SendGeneralCall sends C_IC_NA_1 to the controlled station.
func (t *ICE104Transport) SendGeneralCall(_ context.Context) error {
	if t.master == nil || !t.connected.Load() {
		return fmt.Errorf("%w: general call", ErrNotConnected)
	}
	t.beginGI()
	coa := asdu.CauseOfTransmission{Cause: asdu.Activation}
	if err := t.master.InterrogationCmd(coa, asdu.CommonAddr(t.cfg.CommonAddress), asdu.QOIStation); err != nil {
		t.cancelGI()
		return fmt.Errorf("%w: %v", ErrGeneralCallFailed, err)
	}
	return nil
}

// WaitGeneralCall waits for C_IC_NA_1 / COT=10 or ctx expiration. A timeout
// still allows callers to read whatever arrived in time.
func (t *ICE104Transport) WaitGeneralCall(ctx context.Context) error {
	t.giMu.Lock()
	done := t.giDone
	t.giMu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t *ICE104Transport) beginGI() {
	t.giMu.Lock()
	if t.giDone == nil {
		t.giDone = make(chan struct{})
	}
	t.giMu.Unlock()
}

func (t *ICE104Transport) signalGIDone() {
	t.giMu.Lock()
	if t.giDone != nil {
		close(t.giDone)
		t.giDone = nil
	}
	t.giMu.Unlock()
}

func (t *ICE104Transport) cancelGI() {
	t.giMu.Lock()
	t.giDone = nil
	t.giMu.Unlock()
}

var _ master.Handler = (*transportHandler)(nil)
