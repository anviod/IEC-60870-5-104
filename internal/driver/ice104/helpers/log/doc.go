// Copyright 2026 The IEC104 Authors. All rights reserved.
// Use of this source code is governed by the LICENSE file.

// Package log is the small leveled logging facade used by master and slave.
// It replaces the old top-level clog package; applications can inject any
// LogProvider implementation (zap, logrus, the standard library, ...).
//
// 中文说明：log 包是 master/slave 共用的轻量日志门面，替代原来的 clog 包，
// 可通过 LogProvider 接入 zap、logrus 或标准库日志。
package log
