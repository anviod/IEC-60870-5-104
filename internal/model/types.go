// Package model is a standalone mirror of the subset of edgeCore's
// internal/model types used by the IEC 60870-5-104 driver. It is intentionally
// small: when the driver directory is dropped into edgeCore, the real
// internal/model package provides the same (superset) types.
package model

import "time"

// RegisterType mirrors edgeCore's register type enumeration.
type RegisterType int

// Point is the point configuration passed to ReadPoints/WritePoint.
type Point struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	RegisterType RegisterType     `json:"register_type"`
	FunctionCode byte             `json:"function_code"`
	Address      string           `json:"address"`
	DataType     string           `json:"datatype"`
	ParseType    string           `json:"parse_type,omitempty"`
	Scale        float64          `json:"scale"`
	Offset       float64          `json:"offset"`
	Format       string           `json:"format,omitempty"`
	WordOrder    string           `json:"word_order,omitempty"`
	ReadFormula  string           `json:"read_formula,omitempty"`
	WriteFormula string           `json:"write_formula,omitempty"`
	Unit         string           `json:"unit"`
	ReadWrite    string           `json:"readwrite"`
	Group        string           `json:"group"`
	ScanClass    string           `json:"scan_class,omitempty"`
	ReportMode   string           `json:"report_mode"`
	Threshold    *ThresholdConfig `json:"threshold"`
	DeviceID     string           `json:"-"`
}

// ThresholdConfig mirrors edgeCore's point threshold configuration.
type ThresholdConfig struct {
	High float64 `json:"high"`
	Low  float64 `json:"low"`
}

// Value is the standardized collected value returned by ReadPoints.
type Value struct {
	ChannelID string         `json:"channel_id"`
	DeviceID  string         `json:"device_id"`
	PointID   string         `json:"point_id"`
	Value     any            `json:"value"`
	Quality   string         `json:"quality"`
	TS        time.Time      `json:"timestamp"`
	CachedAt  time.Time      `json:"cachedAt,omitempty"`
	Meta      map[string]any `json:"meta,omitempty"`
}

// DriverConfig is the configuration passed to Driver.Init.
type DriverConfig struct {
	ChannelID string         `json:"channel_id"`
	Protocol  string         `json:"protocol"`
	Config    map[string]any `json:"config"`
}
