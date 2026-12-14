// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

/*
Package ice104 implements the edgeCore southbound driver for IEC 60870-5-104.

包 ice104 实现 edgeCore 的 IEC 60870-5-104 南向采集驱动。

The package follows the standard edgeCore driver layout:

	ice104.go     driver entry point and factory registration
	config.go     device configuration parsing
	protocol.go   IEC 60870-5-104 type identifiers and cause helpers
	decoder.go    model.Point <-> IOA mapping and ASDU decoding
	transport.go  TCP link, STARTDT/STOPDT, interrogation and value cache
	scheduler.go  ReadPoints / WritePoint orchestration

驱动层文件布局：

	ice104.go     驱动入口与工厂注册
	config.go     设备配置解析
	protocol.go   类型标识与传送原因辅助
	decoder.go    点位与 IOA/TI 映射、ASDU 解码
	transport.go  TCP 链路、STARTDT/STOPDT、总召唤与值缓存
	scheduler.go  ReadPoints / WritePoint 编排

The protocol stack is kept as sub-packages beside the driver:

	asdu/       ASDU codec, type identifiers, quality and timestamps
	protocol/   APCI I/S/U frames, k/w window, t0..t3 timers
	master/     master (control centre) role
	slave/      slave (controlled station) role, used by simulators
	cs101/      FT1.2 constants
	helpers/log logging facade
	compat/cs104 compatibility aliases for older go-iecp5 callers

协议栈子包：

	asdu/       ASDU 编解码、类型标识、品质与时标
	protocol/   APCI I/S/U 帧、k/w 窗口、t0~t3 定时器
	master/     主站（控制中心）角色
	slave/      子站（被控站）角色，供模拟器使用
	cs101/      FT1.2 常量
	helpers/log 日志门面
	compat/cs104 旧 cs104 API 兼容别名

The whole internal/driver/ice104 directory is a drop-in replacement for
edgeCore's internal/driver/ice104 package.

整个 internal/driver/ice104 目录可直接放入 edgeCore 的同名路径使用。
*/
package ice104