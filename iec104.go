// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Package iec104 is a pure Go implementation of the IEC 60870-5-104
// telecontrol protocol. It provides both master (control centre) and
// slave (controlled station) roles built on shared APCI/ASDU primitives.
//
// Usage of the library centres on the master and slave sub-packages.
// See the README and docs/最佳实践.md for extended examples.
//
// 中文说明：iec104 包是 IEC 60870-5-104 远动协议的纯 Go 实现，
// 通过 master / slave 子包提供主站（控制中心）和从站（被控站）功能。
package iec104
