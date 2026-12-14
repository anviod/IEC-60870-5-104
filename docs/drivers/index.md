---
layout: section-index
title: IEC 60870-5-104 驱动文档
description: edgeCore IEC 104 南向驱动的说明、设计、集成与测试文档
---

# IEC 60870-5-104 驱动

| 文档 | 内容 |
| :--- | :--- |
| [ICE104.md](ICE104.md) | 注册名、配置参数、点位映射、读写流程 |
| [ICE104_设计说明.md](ICE104_设计说明.md) | 目录职责、分层关系、关键流程与 shim 说明 |
| [ICE104_集成指南.md](ICE104_集成指南.md) | 拷入 edgeCore、建通道、建点位与验证步骤 |
| [ICE104_测试文档.md](ICE104_测试文档.md) | 测试分层、端到端场景、异常场景与验证记录 |

实现目录：`internal/driver/ice104/`。
