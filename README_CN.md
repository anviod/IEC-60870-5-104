# edgeCore IEC 60870-5-104 采集驱动

[English](README.md) · [驱动说明](docs/drivers/ICE104.md) · [设计说明](docs/drivers/ICE104_设计说明.md) · [集成指南](docs/drivers/ICE104_集成指南.md) · [最佳实践](docs/最佳实践.md) · [测试文档](docs/drivers/ICE104_测试文档.md)

本仓库是 edgeCore 的 IEC 60870-5-104 南向驱动源码树。`internal/driver/ice104`
目录可以整目录拷入 edgeCore 的同名路径使用；协议栈作为子包随驱动一起提供，
运行时不依赖外部协议库。

## 能力

- 实现 `driver.Driver`，注册名为 `iec60870-5-104`。
- 作为主站连接 IEC 104 从机：建立 TCP 连接、STARTDT、总召唤（C_IC_NA_1），并维护影子缓存。
- 把 `model.Point` 的地址（IOA）、分组与数据类型映射为监视方向类型标识，返回带
  `Good` / `Bad` 品质和 CP56 时标的 `model.Value`。
- 支持单点/双点命令，以及规一化值、标度化值、短浮点设定值。
- 保留原协议栈能力：APCI I/S/U 帧、k/w 窗口、t0~t3 定时器、ASDU 编解码、
  时钟同步、电度总召、读命令和特殊从站（主动拨号）模式。

## 目录

```
iec104/
├── internal/driver/ice104/       # 可直接拷入 edgeCore 的驱动包
│   ├── ice104.go                 # 驱动实现与 init 注册
│   ├── config.go                 # 设备配置解析
│   ├── protocol.go               # 类型标识与传送原因辅助
│   ├── decoder.go                # 点位与 IOA/TI 映射、ASDU 解码
│   ├── transport.go              # TCP 链路、缓存、总召唤
│   ├── scheduler.go              # ReadPoints / WritePoint
│   ├── asdu/                     # ASDU 类型与编解码
│   ├── protocol/                 # APCI 帧与链路参数
│   ├── master/                   # 主站角色，驱动直接使用
│   ├── slave/                    # 子站角色，供模拟器与测试使用
│   ├── cs101/ helpers/log/       # 公共辅助包
│   └── compat/cs104/             # 旧 cs104 API 兼容层
├── internal/driver/interface.go  # 独立构建用的 edgeCore 接口镜像
├── internal/model/types.go       # 独立构建用的 edgeCore 模型镜像
├── cmd/                          # 主站/从站模拟器
├── docs/drivers/                 # 驱动文档
└── Makefile, .github/workflows/  # 构建与 CI
```

`ice104` 目录之外的两个 shim 文件只用于让本仓库脱离 edgeCore 也能编译和测试，
集成时不要拷入 edgeCore——那里已经有对应的真实包。

## 集成方式

把 `internal/driver/ice104` 拷入 edgeCore 同名路径，确认 `cmd/main.go` 已空白导入
`github.com/anviod/IEC-60870-5-104/internal/driver/ice104`，再按协议名
`iec60870-5-104` 建通道即可。步骤见 [ICE104_集成指南.md](docs/drivers/ICE104_集成指南.md)。

## 构建与测试

```bash
make all      # vet + 短测试 + 构建检查
make build    # 构建全部包与模拟器
make test     # 完整测试
make cross    # 可选的交叉编译矩阵
```

## 许可

见 [LICENSE](LICENSE)。
