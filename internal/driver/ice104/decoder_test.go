package ice104

import (
	"testing"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/model"
)

func TestDecoderParseAddress(t *testing.T) {
	d := NewICE104Decoder()
	for input, want := range map[string]uint32{"1": 1, "0x0102": 258, "16777215": 0xFFFFFF} {
		got, err := d.ParseAddress(input)
		if err != nil || got != want {
			t.Fatalf("ParseAddress(%q) = %d, %v; want %d", input, got, err, want)
		}
	}
	for _, input := range []string{"", "abc", "16777216"} {
		if _, err := d.ParseAddress(input); err == nil {
			t.Fatalf("ParseAddress(%q) should fail", input)
		}
	}
}

func TestDecoderPointMeta(t *testing.T) {
	d := NewICE104Decoder()
	typeID, ioa, err := d.PointMeta(model.Point{Address: "0x10", Group: "M_ME_NB_1", DataType: "INT16"})
	if err != nil || typeID != typeM_ME_NB_1 || ioa != 16 {
		t.Fatalf("PointMeta = %d, %d, %v", typeID, ioa, err)
	}
	typeID, _, err = d.PointMeta(model.Point{Address: "5", DataType: "BOOL"})
	if err != nil || typeID != typeM_SP_NA_1 {
		t.Fatalf("inferred type = %d, %v", typeID, err)
	}
	if typeID = resolveCommandTypeID("C_SC_NA_1", "BOOL"); typeID != typeC_SC_NA_1 {
		t.Fatalf("command type = %d", typeID)
	}
}

func TestDecoderPointKeyCollapsesTimeTags(t *testing.T) {
	d := NewICE104Decoder()
	if got, want := d.PointKey(typeM_ME_TF_1, 7), d.PointKey(typeM_ME_NC_1, 7); got != want {
		t.Fatalf("key %q != %q", got, want)
	}
}

func TestDecoderDecodeASDU(t *testing.T) {
	a := asdu.NewASDU(asdu.ParamsWide, asdu.Identifier{
		Type:       asdu.M_SP_NA_1,
		Variable:   asdu.VariableStruct{Number: 2},
		Coa:        asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
		CommonAddr: 1,
	})
	a.AppendInfoObjAddr(10)
	a.AppendBytes(0x01) // ON, good
	a.AppendInfoObjAddr(11)
	a.AppendBytes(0x81) // ON, invalid

	d := NewICE104Decoder()
	points := d.DecodeASDU(a)
	if len(points) != 2 {
		t.Fatalf("decoded %d points", len(points))
	}
	if points[0].IOA != 10 || points[0].Value != true || points[0].Quality != "Good" {
		t.Fatalf("first point = %+v", points[0])
	}
	if points[1].IOA != 11 || points[1].Quality != "Bad" {
		t.Fatalf("second point = %+v", points[1])
	}
	if points[0].TS.IsZero() {
		t.Fatal("timestamp should be filled")
	}
}

func TestDecoderToModelValue(t *testing.T) {
	ts := time.Unix(1000, 0)
	got := NewICE104Decoder().ToModelValue(model.Point{ID: "p1"}, cachedPoint{
		Value: 42, Quality: "Good", TS: ts,
	})
	if got.PointID != "p1" || got.Value != 42 || got.Quality != "Good" || !got.TS.Equal(ts) {
		t.Fatalf("value = %+v", got)
	}
}
