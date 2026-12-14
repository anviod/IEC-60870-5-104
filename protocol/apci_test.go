package protocol

import (
	"reflect"
	"testing"
)

func TestIAPCI_String(t *testing.T) {
	tests := []struct {
		name string
		this IAPCI
		want string
	}{
		{"iFrame", IAPCI{SendSN: 0x02, RcvSN: 0x02}, "I[sendNO: 2, recvNO: 2]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.this.String(); got != tt.want {
				t.Errorf("APCI.String() = %v, want %v", got, tt.want)
			}
		})
	}
}
func TestSAPCI_String(t *testing.T) {
	tests := []struct {
		name string
		this SAPCI
		want string
	}{
		{"sFrame", SAPCI{RcvSN: 123}, "S[recvNO: 123]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.this.String(); got != tt.want {
				t.Errorf("APCI.String() = %v, want %v", got, tt.want)
			}
		})
	}
}
func TestUAPCI_String(t *testing.T) {
	tests := []struct {
		name string
		this UAPCI
		want string
	}{
		{"uFrame", UAPCI{Function: UStartDTActive}, "U[Function: StartDtActive]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.this.String(); got != tt.want {
				t.Errorf("APCI.String() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_newIFrame(t *testing.T) {
	type args struct {
		asdu   []byte
		SendSN uint16
		RcvSN  uint16
	}
	tests := []struct {
		name    string
		args    args
		want    []byte
		wantErr bool
	}{
		{
			"asdu out of range",
			args{asdu: make([]byte, 250)},
			nil,
			true,
		},
		{
			"asdu right",
			args{[]byte{0x01, 0x02}, 0x06, 0x07},
			[]byte{StartFrame, 0x06, 0x0c, 0x00, 0x0e, 0x00, 0x01, 0x02},
			false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewIFrame(tt.args.SendSN, tt.args.RcvSN, tt.args.asdu)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewIFrame() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewIFrame() = % x, want % x", got, tt.want)
			}
		})
	}
}

func Test_newSFrame(t *testing.T) {
	type args struct {
		RcvSN uint16
	}
	tests := []struct {
		name string
		args args
		want []byte
	}{
		{"", args{0x06}, []byte{StartFrame, 0x04, 0x01, 0x00, 0x0c, 0x00}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewSFrame(tt.args.RcvSN); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewSFrame() = % x, want % x", got, tt.want)
			}
		})
	}
}

func Test_newUFrame(t *testing.T) {
	type args struct {
		which byte
	}
	tests := []struct {
		name string
		args args
		want []byte
	}{
		{"", args{UStopDTActive}, []byte{StartFrame, 0x04, 0x13, 0x00, 0x00, 0x00}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewUFrame(tt.args.which); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewUFrame() = % x, want % x", got, tt.want)
			}
		})
	}
}

func Test_parse(t *testing.T) {
	type args struct {
		apdu []byte
	}
	tests := []struct {
		name    string
		args    args
		want    interface{}
		want1   []byte
		wantErr bool
	}{
		{
			"IAPCI",
			args{[]byte{StartFrame, 0x04, 0x02, 0x00, 0x03, 0x00}},
			IAPCI{SendSN: 0x01, RcvSN: 0x01},
			[]byte{},
			false,
		},
		{
			"SAPCI",
			args{[]byte{StartFrame, 0x04, 0x01, 0x00, 0x02, 0x00}},
			SAPCI{RcvSN: 0x01},
			[]byte{},
			false,
		},
		{
			"UAPCI",
			args{[]byte{StartFrame, 0x04, 0x07, 0x00, 0x00, 0x00}},
			UAPCI{UStartDTActive},
			[]byte{},
			false,
		},
		{
			"short apdu (5 bytes) must error, not panic",
			args{[]byte{StartFrame, 0x04, 0x07, 0x00, 0x00}},
			nil,
			nil,
			true,
		},
		{
			"empty apdu must error, not panic",
			args{nil},
			nil,
			nil,
			true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, got1, err := ParseAPDU(tt.args.apdu)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseAPDU() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseAPDU() got = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(got1, tt.want1) {
				t.Errorf("ParseAPDU() got1 = %v, want %v", got1, tt.want1)
			}
		})
	}
}
