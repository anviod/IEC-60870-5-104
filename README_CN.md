# IEC 60870-5-104

[![CI](https://github.com/anviod/IEC-60870-5-104/actions/workflows/ci.yml/badge.svg)](https://github.com/anviod/IEC-60870-5-104/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/anviod/IEC-60870-5-104.svg)](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104)

纯 Go 实现的 IEC 60870-5-104 远动协议库，同时提供
**主站**（控制中心/客户端）和**从站**（被控站/服务端）两种角色。

[English](README.md) | [最佳实践](docs/最佳实践.md)

## 功能特性

- 完整的 APCI (I/S/U 帧) 编解码，使用 `sync.Pool` 管理缓冲区。
- ASDU 类型定义与编解码器，覆盖监视、控制和系统三个方向。
- 主站角色：自动重连、STARTDT/STOPDT 握手、总召唤、时钟同步、
  读命令、控制命令（C_SC、C_DC、C_SE、C_BO）、k/w 流量控制。
- 从站角色：多会话监听、总召应答处理、主动上送、主动拨号
  `SlaveSpecial` 模式、广播。
- 中英文双语文档注释和辅助类型。

## 安装

```bash
go get github.com/anviod/IEC-60870-5-104@v0.0.1
```

## 快速开始

### 主站（控制中心）

```go
opt := master.NewOption()
opt.AddRemoteServer("tcp://127.0.0.1:2404")

m := master.NewMaster(master.NoopHandler{}, opt)
_ = m.StartContext(context.Background())
defer m.Close()
```

### 从站（被控站）

```go
type h struct{ slave.NoopHandler }
func (h) InterrogationHandler(c asdu.Connect, a *asdu.ASDU, _ asdu.QualifierOfInterrogation) error {
    if err := a.SendReplyMirror(c, asdu.ActivationCon); err != nil { return err }
    return a.SendReplyMirror(c, asdu.ActivationTerm)
}

srv := slave.NewSlave(h{})
_ = srv.StartContext(context.Background(), ":2404")
defer srv.Close()
```

更多示例见 [cmd/](cmd/) 和 [最佳实践](docs/最佳实践.md)。

## 包结构

| 包 | 说明 |
| :--- | :--- |
| [`master`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/master) | 主站/客户端角色 |
| [`slave`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/slave) | 从站/服务端角色 |
| [`asdu`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/asdu) | ASDU 类型定义、编解码器和辅助函数 |
| [`protocol`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/protocol) | APCI 帧常量、配置和缓冲池 |
| [`helpers/log`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/helpers/log) | 轻量日志门面 |
| [`cs104`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/cs104) | go-iecp5/cs104 源码兼容层 |

## 许可证

详见 [LICENSE](LICENSE)。

## 致谢

本库基于并参考了 [thinkgos/go-iecp5](https://github.com/thinkgos/go-iecp5)。感谢上游项目及其贡献者为 IEC 60870-5-104 协议实现提供的基础工作。
