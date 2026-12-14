package ice104

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

// ICE104Scheduler implements the data-facing part of the edgeCore driver.
type ICE104Scheduler struct {
	transport *ICE104Transport
	decoder   *ICE104Decoder
	cfg       deviceConfig
}

func NewICE104Scheduler(transport *ICE104Transport, decoder *ICE104Decoder, cfg map[string]any) *ICE104Scheduler {
	return &ICE104Scheduler{transport: transport, decoder: decoder, cfg: parseDeviceConfig(cfg)}
}

func (s *ICE104Scheduler) timeout() time.Duration {
	if s.cfg.T1 > 0 {
		return s.cfg.T1
	}
	return 15 * time.Second
}

// ReadPoints returns the latest cached values using the device defaults.
// Polled points trigger a station interrogation first; event/Subscribe points
// rely on spontaneous ASDUs. Use ReadPointsWithOptions to tune one call.
func (s *ICE104Scheduler) ReadPoints(ctx context.Context, points []model.Point) (map[string]model.Value, error) {
	return s.ReadPointsWithOptions(ctx, points, ReadOptions{})
}

// ReadPointsWithOptions returns the latest cached values with per-call timeout
// and cache polling interval. A zero-value Options selects the defaults.
func (s *ICE104Scheduler) ReadPointsWithOptions(ctx context.Context, points []model.Point, opts ReadOptions) (map[string]model.Value, error) {
	if s.transport == nil || !s.transport.IsConnected() {
		return nil, fmt.Errorf("%w: read points", ErrNotConnected)
	}
	out := make(map[string]model.Value, len(points))
	if len(points) == 0 {
		return out, nil
	}

	needsGeneralCall := false
	for _, p := range points {
		if p.ReportMode == "event" || p.ReadWrite == "Subscribe" {
			continue
		}
		needsGeneralCall = true
		break
	}
	if needsGeneralCall && !opts.SkipGeneralCall {
		callCtx, cancel := context.WithTimeout(ctx, opts.getTimeout(s.timeout()))
		err := s.transport.SendGeneralCall(callCtx)
		if err == nil {
			err = s.transport.WaitGeneralCall(callCtx)
		}
		cancel()
		if err != nil && !errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
			return nil, err
		}
	}

	// A single ticker is reused for all points. time.After inside the inner
	// loop would allocate a timer per iteration and leave it alive until it
	// fires, which is wasteful on large point lists.
	deadline := time.Now().Add(opts.getTimeout(s.timeout()))
	poll := time.NewTicker(opts.getPollInterval())
	defer poll.Stop()
	for _, p := range points {
		typeID, ioa, err := s.decoder.PointMeta(p)
		if err != nil {
			out[p.ID] = model.Value{PointID: p.ID, Quality: "Bad", TS: time.Now()}
			continue
		}
		key := s.decoder.PointKey(typeID, ioa)
		var cp cachedPoint
		var ok bool
		for time.Now().Before(deadline) {
			if cp, ok = s.transport.GetCached(key); ok {
				break
			}
			select {
			case <-ctx.Done():
				return out, ctx.Err()
			case <-poll.C:
			}
		}
		if !ok {
			out[p.ID] = model.Value{PointID: p.ID, Quality: "Bad", TS: time.Now()}
			continue
		}
		out[p.ID] = s.decoder.ToModelValue(p, cp)
	}
	return out, nil
}

// WritePoint sends a control-direction ASDU using the master role.
func (s *ICE104Scheduler) WritePoint(ctx context.Context, point model.Point, value any) error {
	m := s.transport.Master()
	if m == nil || !s.transport.IsConnected() {
		return fmt.Errorf("%w: write point", ErrNotConnected)
	}
	ioa, err := s.decoder.ParseAddress(point.Address)
	if err != nil {
		return fmt.Errorf("%w: %q: %v", ErrInvalidAddress, point.Address, err)
	}
	typeID := resolveCommandTypeID(point.Group, point.DataType)
	coa := asdu.CauseOfTransmission{Cause: asdu.Activation}
	ca := asdu.CommonAddr(s.cfg.CommonAddress)
	addr := asdu.InfoObjAddr(ioa)

	switch typeID {
	case typeC_SC_NA_1:
		return asdu.SingleCmd(m, asdu.C_SC_NA_1, coa, ca, asdu.SingleCommandInfo{Ioa: addr, Value: commandBool(value)})
	case typeC_DC_NA_1:
		dp := asdu.DCOOff
		if commandBool(value) {
			dp = asdu.DCOOn
		}
		return asdu.DoubleCmd(m, asdu.C_DC_NA_1, coa, ca, asdu.DoubleCommandInfo{Ioa: addr, Value: dp})
	case typeC_SE_NA_1:
		f := math.Max(-1, math.Min(1, commandFloat(value)))
		return asdu.SetpointCmdNormal(m, asdu.C_SE_NA_1, coa, ca,
			asdu.SetpointCommandNormalInfo{Ioa: addr, Value: asdu.Normalize(int16(f * 32767))})
	case typeC_SE_NB_1:
		n := clampInt16(commandInt(value))
		return asdu.SetpointCmdScaled(m, asdu.C_SE_NB_1, coa, ca,
			asdu.SetpointCommandScaledInfo{Ioa: addr, Value: n})
	case typeC_SE_NC_1:
		return asdu.SetpointCmdFloat(m, asdu.C_SE_NC_1, coa, ca,
			asdu.SetpointCommandFloatInfo{Ioa: addr, Value: float32(commandFloat(value))})
	case typeC_BO_NA_1:
		return asdu.BitsString32Cmd(m, asdu.C_BO_NA_1, coa, ca,
			asdu.BitsString32CommandInfo{Ioa: addr, Value: uint32(commandInt(value))})
	default:
		return fmt.Errorf("%w: typeID %d", ErrUnsupportedType, typeID)
	}
}

func clampInt16(v int64) int16 {
	if v > math.MaxInt16 {
		return math.MaxInt16
	}
	if v < math.MinInt16 {
		return math.MinInt16
	}
	return int16(v)
}

func commandBool(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
		return v == "1" || strings.EqualFold(v, "on")
	default:
		return commandFloat(value) != 0
	}
}

func commandFloat(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
	}
	return 0
}

func commandInt(value any) int64 {
	switch v := value.(type) {
	case int:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	case string:
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil {
			return parsed
		}
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return int64(parsed)
		}
	}
	return 0
}
