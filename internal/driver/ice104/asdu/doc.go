// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

/*
Package asdu implements the IEC 60870-5-101/104 Application Service Data Unit.

包 asdu 实现 IEC 60870-5-101/104 的应用服务数据单元编解码。

It covers type identifiers (TI), causes of transmission (COT), common
addresses, information object addresses (IOA), quality descriptors and
CP56Time2a timestamps. The two directions are separated by convention:

监视方向（从站到主站）常用类型：

	M_SP_NA_1, M_DP_NA_1, M_ST_NA_1, M_ME_NA_1, M_ME_NB_1, M_ME_NC_1

控制方向（主站到从站）常用类型：

	C_SC_NA_1, C_DC_NA_1, C_SE_NA_1, C_SE_NB_1, C_SE_NC_1, C_IC_NA_1

Typical usage / 典型用法：

	pack := asdu.NewASDU(asdu.ParamsWide, asdu.Identifier{
		TypeID:   asdu.M_ME_NA_1,
		Variable: asdu.VariableStruct{Number: 1},
		Coa:      asdu.CauseOfTransmission{Cause: asdu.Spontaneous},
		CommonAddr: 1,
	})
	_ = pack.AppendInfoObjAddr(1)
	pack.AppendBytes(asdu.Normalize(8192), byte(asdu.QDSGood))
	wire, err := pack.MarshalBinary()

UnmarshalBinary copies the information objects into an internal bootstrap
buffer, so the caller may reuse the source APDU buffer immediately after
decoding. The driver's receive path relies on this property.

UnmarshalBinary 会把信息体拷贝到内部缓冲，因此调用方在解码后即可复用源 APDU
缓冲区；驱动的接收路径依赖这一特性。
*/
package asdu
