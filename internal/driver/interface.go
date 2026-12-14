// Package driver mirrors the edgeCore driver contract. It exists only so this
// standalone driver source tree can be compiled and tested outside edgeCore.
// When the internal/driver/ice104 directory is copied into edgeCore, the real
// edgeCore package of the same import path is used instead.
package driver

import (
	"context"
	"sync"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/model"
)

// HealthStatus represents the health of the driver connection.
type HealthStatus int

const (
	HealthStatusUnknown HealthStatus = iota
	HealthStatusGood
	HealthStatusBad
)

// Driver is the unified interface implemented by every edgeCore protocol driver.
type Driver interface {
	Init(cfg model.DriverConfig) error
	Connect(ctx context.Context) error
	Disconnect() error
	ReadPoints(ctx context.Context, points []model.Point) (map[string]model.Value, error)
	WritePoint(ctx context.Context, point model.Point, value any) error
	Health() HealthStatus
	SetSlaveID(slaveID uint8) error
	SetDeviceConfig(config map[string]any) error
	GetConnectionMetrics() (connectionSeconds int64, reconnectCount int64, localAddr string, remoteAddr string, lastDisconnectTime time.Time)
}

// Scanner is the optional discovery interface.
type Scanner interface {
	Scan(ctx context.Context, params map[string]any) (any, error)
}

// ObjectScanner is the optional object/point discovery interface.
type ObjectScanner interface {
	ScanObjects(ctx context.Context, config map[string]any) (any, error)
}

// DeviceCollectionResetter is optional for drivers with per-device caches.
type DeviceCollectionResetter interface {
	ResetDeviceCollection(deviceID string)
}

// ReconnectScheduler is optional for drivers with background reconnects.
type ReconnectScheduler interface {
	ScheduleReconnect(ctx context.Context, timeout time.Duration)
}

// LinkMutexBinder lets ChannelManager inject the per-channel mutex.
type LinkMutexBinder interface {
	BindLinkMutex(mu *sync.Mutex)
}

// Factory creates a new driver instance.
type Factory func() Driver

var drivers = make(map[string]Factory)

// RegisterDriver registers a driver factory under a protocol name.
func RegisterDriver(name string, factory Factory) {
	drivers[name] = factory
}

// GetDriver creates a new driver instance for the given protocol name.
func GetDriver(name string) (Driver, bool) {
	factory, ok := drivers[name]
	if !ok {
		return nil, false
	}
	return factory(), true
}
