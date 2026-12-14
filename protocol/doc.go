// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Package protocol contains the pieces shared by both IEC 60870-5-104 roles:
// APCI frame construction/parsing, link parameters (k/w, t0-t3), TCP dialing
// and the common error values.
//
// 中文说明：protocol 包存放主站(master)与子站(slave)共用的 APCI 帧编解码、
// k/w 与 t0~t3 链路参数、TCP 拨号以及公共错误定义。它不感知具体角色，
// 因此 master 与 slave 可以独立演进而不会互相污染。
package protocol
