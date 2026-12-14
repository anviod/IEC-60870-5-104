package ice104

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

// cachedPoint is the transport-level representation of one decoded ASDU object.
type cachedPoint struct {
	TypeID  byte
	IOA     uint32
	Value   any
	Quality string
	TS      time.Time
}

// ICE104Decoder converts edgeCore points to IEC 104 addresses and decodes
// received ASDUs into cached values.
type ICE104Decoder struct{}

func NewICE104Decoder() *ICE104Decoder { return &ICE104Decoder{} }

// ParseAddress accepts decimal and 0x-prefixed IOA strings.
func (d *ICE104Decoder) ParseAddress(addr string) (uint32, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0, fmt.Errorf("empty IOA address")
	}
	base := 10
	if strings.HasPrefix(strings.ToLower(addr), "0x") {
		base = 16
		addr = addr[2:]
	}
	v, err := strconv.ParseUint(addr, base, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid IOA %q: %w", addr, err)
	}
	if v > 0xFFFFFF {
		return 0, fmt.Errorf("IOA out of range: %d", v)
	}
	return uint32(v), nil
}

// PointKey identifies one cached value by monitor type and IOA.
func (d *ICE104Decoder) PointKey(typeID byte, ioa uint32) string {
	return fmt.Sprintf("%d:%d", baseTypeID(typeID), ioa)
}

// PointMeta resolves the monitor TI and IOA for an edgeCore point.
func (d *ICE104Decoder) PointMeta(p model.Point) (typeID byte, ioa uint32, err error) {
	ioa, err = d.ParseAddress(p.Address)
	if err != nil {
		return 0, 0, err
	}
	return resolveTypeID(p.Group, p.DataType), ioa, nil
}

// DecodeASDU extracts all monitor-direction values carried by an ASDU.
func (d *ICE104Decoder) DecodeASDU(a *asdu.ASDU) []cachedPoint {
	if a == nil {
		return nil
	}
	keyType := baseTypeID(byte(a.Type))
	out := make([]cachedPoint, 0, int(a.Variable.Number))
	add := func(ioa asdu.InfoObjAddr, value any, qds asdu.QualityDescriptor, ts time.Time) {
		if ts.IsZero() {
			ts = time.Now()
		}
		out = append(out, cachedPoint{
			TypeID:  keyType,
			IOA:     uint32(ioa),
			Value:   value,
			Quality: quality(qds),
			TS:      ts,
		})
	}

	switch a.Type {
	case asdu.M_SP_NA_1, asdu.M_SP_TA_1, asdu.M_SP_TB_1:
		for _, v := range a.GetSinglePoint() {
			add(v.Ioa, v.Value, v.Qds, v.Time)
		}
	case asdu.M_DP_NA_1, asdu.M_DP_TA_1, asdu.M_DP_TB_1:
		for _, v := range a.GetDoublePoint() {
			bad := v.Qds | qdpQuality(v.Value)
			add(v.Ioa, v.Value == asdu.DPIDeterminedOn, bad, v.Time)
		}
	case asdu.M_ST_NA_1, asdu.M_ST_TA_1, asdu.M_ST_TB_1:
		for _, v := range a.GetStepPosition() {
			add(v.Ioa, v.Value.Val, v.Qds, v.Time)
		}
	case asdu.M_BO_NA_1, asdu.M_BO_TA_1, asdu.M_BO_TB_1:
		for _, v := range a.GetBitString32() {
			add(v.Ioa, v.Value, v.Qds, v.Time)
		}
	case asdu.M_ME_NA_1, asdu.M_ME_TA_1, asdu.M_ME_TD_1, asdu.M_ME_ND_1:
		for _, v := range a.GetMeasuredValueNormal() {
			add(v.Ioa, v.Value.Float64(), v.Qds, v.Time)
		}
	case asdu.M_ME_NB_1, asdu.M_ME_TB_1, asdu.M_ME_TE_1:
		for _, v := range a.GetMeasuredValueScaled() {
			add(v.Ioa, v.Value, v.Qds, v.Time)
		}
	case asdu.M_ME_NC_1, asdu.M_ME_TC_1, asdu.M_ME_TF_1:
		for _, v := range a.GetMeasuredValueFloat() {
			add(v.Ioa, v.Value, v.Qds, v.Time)
		}
	case asdu.M_IT_NA_1, asdu.M_IT_TA_1, asdu.M_IT_TB_1:
		for _, v := range a.GetIntegratedTotals() {
			qds := asdu.QDSGood
			if v.Value.IsInvalid {
				qds |= asdu.QDSInvalid
			}
			add(v.Ioa, v.Value.CounterReading, qds, v.Time)
		}
	}
	return out
}

func qdpQuality(v asdu.DoublePoint) asdu.QualityDescriptor {
	if v == asdu.DPIIndeterminateOrIntermediate || v == asdu.DPIIndeterminate {
		return asdu.QDSInvalid
	}
	return asdu.QDSGood
}

func quality(qds asdu.QualityDescriptor) string {
	if qds&(asdu.QDSInvalid|asdu.QDSNotTopical|asdu.QDSBlocked) != 0 {
		return "Bad"
	}
	return "Good"
}

// ToModelValue converts a cached value into edgeCore's model.Value.
func (d *ICE104Decoder) ToModelValue(p model.Point, cp cachedPoint) model.Value {
	return model.Value{
		PointID: p.ID,
		Value:   cp.Value,
		Quality: cp.Quality,
		TS:      cp.TS,
	}
}
