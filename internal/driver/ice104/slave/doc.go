// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Package slave implements the IEC 60870-5-104 slave / controlled-station role.
//
// A Slave listens on TCP port 2404 (2404 is the IANA port; 19998 is the TLS
// port), accepts one or more master sessions and answers interrogation, read
// and clock-sync requests through a Handler. NewSlave + Start is the preferred
// entry point; ListenAndServer is retained for compatibility.
//
// 中文说明：slave 包实现 IEC104 子站（被控站）角色，监听 2404 端口，处理主站的总召、
// 读命令与对时请求。edgeCore 模拟从站的 SlaveDriver 构建在此包之上。
package slave
