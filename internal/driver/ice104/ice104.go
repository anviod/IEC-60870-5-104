package ice104

import (
	"context"
	"fmt"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

func init() {
	driver.RegisterDriver("iec60870-5-104", func() driver.Driver {
		return NewICE104Driver()
	})
}

// ICE104Driver is the edgeCore driver for IEC 60870-5-104 controlled stations.
type ICE104Driver struct {
	config    model.DriverConfig
	transport *ICE104Transport
	decoder   *ICE104Decoder
	scheduler *ICE104Scheduler
}

func NewICE104Driver() driver.Driver { return &ICE104Driver{} }

func (d *ICE104Driver) Init(cfg model.DriverConfig) error {
	d.config = cfg
	d.decoder = NewICE104Decoder()
	d.transport = NewICE104Transport(cfg.Config)
	d.scheduler = NewICE104Scheduler(d.transport, d.decoder, cfg.Config)
	return nil
}

func (d *ICE104Driver) Connect(ctx context.Context) error {
	return d.ConnectWithOptions(ctx, ConnectOptions{})
}

// ConnectWithOptions is the tunable form of Connect. It is not part of
// driver.Driver; use it when a single connection needs a different timeout or
// STARTDT poll interval than the device configuration provides.
func (d *ICE104Driver) ConnectWithOptions(ctx context.Context, opts ConnectOptions) error {
	if d.transport == nil {
		return fmt.Errorf("%w: Connect", ErrNotInitialized)
	}
	if err := d.transport.ConnectWithOptions(ctx, opts); err != nil {
		return fmt.Errorf("ice104 connection failed: %w", err)
	}
	return nil
}

func (d *ICE104Driver) Disconnect() error {
	if d.transport != nil {
		return d.transport.Disconnect()
	}
	return nil
}

func (d *ICE104Driver) Health() driver.HealthStatus {
	if d.transport == nil || !d.transport.IsConnected() {
		return driver.HealthStatusBad
	}
	return driver.HealthStatusGood
}

func (d *ICE104Driver) SetSlaveID(_ uint8) error { return nil }

func (d *ICE104Driver) SetDeviceConfig(config map[string]any) error {
	if len(config) == 0 {
		return nil
	}
	// Parse once: both the link and the scheduler must see the same config.
	cfg := parseDeviceConfig(config)
	if d.transport != nil {
		d.transport.cfg = cfg
	}
	if d.scheduler != nil {
		d.scheduler.cfg = cfg
	}
	return nil
}

func (d *ICE104Driver) GetConnectionMetrics() (connectionSeconds int64, reconnectCount int64, localAddr string, remoteAddr string, lastDisconnectTime time.Time) {
	if d.transport != nil {
		return d.transport.GetConnectionMetrics()
	}
	if len(d.config.Config) > 0 {
		remoteAddr = parseDeviceConfig(d.config.Config).remoteAddr()
	}
	return
}

func (d *ICE104Driver) ReadPoints(ctx context.Context, points []model.Point) (map[string]model.Value, error) {
	return d.ReadPointsWithOptions(ctx, points, ReadOptions{})
}

// ReadPointsWithOptions is the tunable form of ReadPoints. It is not part of
// driver.Driver; use it when edgeCore's default timing needs to be overridden
// for a specific read, for example a longer T1 on a slow RTU link.
func (d *ICE104Driver) ReadPointsWithOptions(ctx context.Context, points []model.Point, opts ReadOptions) (map[string]model.Value, error) {
	if d.scheduler == nil {
		return nil, fmt.Errorf("%w: ReadPoints", ErrNotInitialized)
	}
	return d.scheduler.ReadPointsWithOptions(ctx, points, opts)
}

func (d *ICE104Driver) WritePoint(ctx context.Context, point model.Point, value any) error {
	if d.scheduler == nil {
		return fmt.Errorf("%w: WritePoint", ErrNotInitialized)
	}
	return d.scheduler.WritePoint(ctx, point, value)
}

var (
	_ driver.Driver = (*ICE104Driver)(nil)
)
