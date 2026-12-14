// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Package master implements the IEC 60870-5-104 master (control centre) role.
//
// A Master dials a remote slave on port 2404, performs STARTDT/STOPDT link
// control, keeps the k/w send/receive window, and dispatches received ASDUs to
// a Handler. Typical usage:
//
//	opt := master.NewOption()
//	_ = opt.AddRemoteServer("tcp://127.0.0.1:2404")
//	m := master.NewMaster(master.NoopHandler{}, opt)
//	m.SetOnConnectHandler(func(c *master.Master) { c.SendStartDt() })
//	_ = m.Start()
//	defer m.Close()
//
// 中文说明：master 包实现 IEC104 主站角色，负责拨号、STARTDT/STOPDT、
// k/w 窗口管理以及 ASDU 分发。edgeCore 采集侧使用的 MasterDriver 构建在此包之上。
package master
