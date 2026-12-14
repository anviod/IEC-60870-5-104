# IEC 60870-5-104

[![CI](https://github.com/anviod/IEC-60870-5-104/actions/workflows/ci.yml/badge.svg)](https://github.com/anviod/IEC-60870-5-104/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/anviod/IEC-60870-5-104.svg)](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104)

A pure Go library for the IEC 60870-5-104 telecontrol protocol, implementing both
**master** (control centre / client) and **slave** (controlled station / server) roles.

[中文文档](README_CN.md) | [Best Practices / 最佳实践](docs/最佳实践.md)

## Features

- Full APCI (I / S / U frame) encoding and decoding with `sync.Pool` buffer management.
- ASDU type definitions and codec for monitoring, control and system ASDU directions.
- Master role: auto-reconnect, STARTDT / STOPDT handshake, general interrogation,
  clock sync, read, commands (C_SC, C_DC, C_SE, C_BO), k/w flow control.
- Slave role: multi-session listener, interrogation handler, spontaneous
  transmission, dial-out `SlaveSpecial` mode, broadcast.
- Bilingual doc comments and helper types throughout.

## Install

```bash
go get github.com/anviod/IEC-60870-5-104@v0.0.1
```

## Quick start

### Master (control centre)

```go
opt := master.NewOption()
opt.AddRemoteServer("tcp://127.0.0.1:2404")

m := master.NewMaster(master.NoopHandler{}, opt)
_ = m.StartContext(context.Background())
defer m.Close()
```

### Slave (controlled station)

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

More examples in [cmd/](cmd/) and [Best Practices / 最佳实践](docs/最佳实践.md).

## Packages

| Package | Description |
| :--- | :--- |
| [`master`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/master) | Control centre / client role |
| [`slave`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/slave) | Controlled station / server role |
| [`asdu`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/asdu) | ASDU type definitions, codec and helpers |
| [`protocol`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/protocol) | APCI frame constants, config and buffer pool |
| [`helpers/log`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/helpers/log) | Lightweight logging facade |
| [`cs104`](https://pkg.go.dev/github.com/anviod/IEC-60870-5-104/cs104) | Source-compatibility shim for go-iecp5/cs104 |

## License

See [LICENSE](LICENSE).

## Acknowledgements

This library is based on and inspired by [thinkgos/go-iecp5](https://github.com/thinkgos/go-iecp5). We gratefully thank the upstream project and its contributors for the original IEC 60870-5-104 implementation.
