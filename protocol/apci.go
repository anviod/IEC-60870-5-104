// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package protocol

import (
	"fmt"

	"github.com/anviod/IEC-60870-5-104/asdu"
)

const StartFrame byte = 0x68 // 启动字符

// APDU form Max size 255
//
//	|              APCI                   |       ASDU         |
//	| start | APDU length | control field |       ASDU         |
//	                 |          APDU field size(253)           |
//
// bytes|    1  |    1   |        4           |                    |
const (
	APCICtlFieldSize = 4 // control filed(4)

	APDUSizeMax      = 255                                 // start(1) + length(1) + control field(4) + ASDU
	APDUFieldSizeMax = APCICtlFieldSize + asdu.ASDUSizeMax // control field(4) + ASDU
)

// U帧 控制域功能
const (
	UStartDTActive  byte = 4 << iota // 启动激活 0x04
	UStartDTConfirm                  // 启动确认 0x08
	UStopDTActive                    // 停止激活 0x10
	UStopDTConfirm                   // 停止确认 0x20
	UTestFRActive                    // 测试激活 0x40
	UTestFRConfirm                   // 测试确认 0x80
)

// I帧 含apci和asdu 信息帧.用于编号的信息传输 information
type IAPCI struct {
	SendSN, RcvSN uint16
}

func (sf IAPCI) String() string {
	return fmt.Sprintf("I[sendNO: %d, recvNO: %d]", sf.SendSN, sf.RcvSN)
}

// S帧 只含apci S帧用于主要用确认帧的正确传输,协议称是监视. supervisory
type SAPCI struct {
	RcvSN uint16
}

func (sf SAPCI) String() string {
	return fmt.Sprintf("S[recvNO: %d]", sf.RcvSN)
}

// U帧 只含apci 未编号控制信息 unnumbered
type UAPCI struct {
	Function byte // bit8 测试确认
}

func (sf UAPCI) String() string {
	var s string
	switch sf.Function {
	case UStartDTActive:
		s = "StartDtActive"
	case UStartDTConfirm:
		s = "StartDtConfirm"
	case UStopDTActive:
		s = "StopDtActive"
	case UStopDTConfirm:
		s = "StopDtConfirm"
	case UTestFRActive:
		s = "TestFrActive"
	case UTestFRConfirm:
		s = "TestFrConfirm"
	default:
		s = "Unknown"
	}
	return fmt.Sprintf("U[Function: %s]", s)
}

// NewIFrame 创建I帧 ,返回apdu
func NewIFrame(SendSN, RcvSN uint16, asdus []byte) ([]byte, error) {
	if len(asdus) > asdu.ASDUSizeMax {
		return nil, fmt.Errorf("ASDU filed large than max %d", asdu.ASDUSizeMax)
	}

	b := make([]byte, len(asdus)+6)

	b[0] = StartFrame
	b[1] = byte(len(asdus) + 4)
	b[2] = byte(SendSN << 1)
	b[3] = byte(SendSN >> 7)
	b[4] = byte(RcvSN << 1)
	b[5] = byte(RcvSN >> 7)
	copy(b[6:], asdus)

	return b, nil
}

// NewSFrame 创建S帧,返回apdu
func NewSFrame(RcvSN uint16) []byte {
	return []byte{StartFrame, 4, 0x01, 0x00, byte(RcvSN << 1), byte(RcvSN >> 7)}
}

// NewUFrame 创建U帧,返回apdu
func NewUFrame(which byte) []byte {
	return []byte{StartFrame, 4, which | 0x03, 0x00, 0x00, 0x00}
}

// APCI apci 应用规约控制信息
type APCI struct {
	start                  byte
	apduFiledLen           byte // control + asdu 的长度
	ctr1, ctr2, ctr3, ctr4 byte
}

// return frame type , APCI, remain data.
// Returns ErrShortAPDU (instead of panicking) when apdu has fewer than the
// 6 mandatory APCI bytes.
func ParseAPDU(apdu []byte) (interface{}, []byte, error) {
	if len(apdu) < APCICtlFieldSize+2 {
		return nil, nil, ErrShortAPDU
	}
	apci := APCI{apdu[0], apdu[1], apdu[2], apdu[3], apdu[4], apdu[5]}
	if apci.ctr1&0x01 == 0 {
		return IAPCI{
			SendSN: uint16(apci.ctr1)>>1 + uint16(apci.ctr2)<<7,
			RcvSN:  uint16(apci.ctr3)>>1 + uint16(apci.ctr4)<<7,
		}, apdu[6:], nil
	}
	if apci.ctr1&0x03 == 0x01 {
		return SAPCI{
			RcvSN: uint16(apci.ctr3)>>1 + uint16(apci.ctr4)<<7,
		}, apdu[6:], nil
	}
	// apci.ctrl&0x03 == 0x03
	return UAPCI{
		Function: apci.ctr1 & 0xfc,
	}, apdu[6:], nil
}
