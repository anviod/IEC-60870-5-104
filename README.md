# IEC 60870-5-104 Driver for edgeCore

[中文文档](README_CN.md) · [驱动说明](docs/drivers/ICE104.md) · [设计说明](docs/drivers/ICE104_设计说明.md) · [集成指南](docs/drivers/ICE104_集成指南.md) · [最佳实践](docs/最佳实践.md) · [测试文档](docs/drivers/ICE104_测试文档.md)

This repository is the source tree of the edgeCore southbound driver for
IEC 60870-5-104. The whole `internal/driver/ice104` directory is a drop-in
replacement for edgeCore's package of the same path; the protocol stack lives
beside the driver as sub-packages, so no external module is needed at runtime.

## What it does

- Implements `driver.Driver` and registers factory name `iec60870-5-104`.
- Connects to a controlled station (IEC 104 slave) over TCP, performs STARTDT,
  station interrogation (C_IC_NA_1), and keeps a shadow value cache.
- Converts `model.Point` addresses (IOA) and group/data type into monitor TI,
  and returns `model.Value` with `Good` / `Bad` quality and CP56 timestamps.
- Supports single/double commands and scaled/normalized/float setpoints.
- Keeps the original master/slave protocol stack: APCI I/S/U frames, k/w
  windows, t0..t3 timers, ASDU codec, clock sync, counter interrogation,
  read commands and special (dial-out) slave mode.

## Directory layout

```
iec104/
├── internal/driver/ice104/       # drop-in edgeCore driver package
│   ├── ice104.go                 # Driver implementation + init registration
│   ├── config.go                 # deviceConfig parsing
│   ├── protocol.go               # TI/COT helpers
│   ├── decoder.go                # Point <-> IOA/TI, ASDU decoding
│   ├── transport.go              # TCP link, cache, general interrogation
│   ├── scheduler.go              # ReadPoints / WritePoint
│   ├── asdu/                     # ASDU types and codec
│   ├── protocol/                 # APCI frames, link parameters
│   ├── master/                   # master role used by the driver
│   ├── slave/                    # slave role used by simulators/tests
│   ├── cs101/ helpers/log/       # shared helpers
│   └── compat/cs104/             # source-compatibility aliases
├── internal/driver/interface.go  # standalone build shim of edgeCore contract
├── internal/model/types.go       # standalone build shim of edgeCore model
├── cmd/                          # master/slave simulators
├── docs/drivers/                 # driver documentation
└── Makefile, .github/workflows/  # build and CI
```

The two files under `internal/driver/` and `internal/model/` outside the
`ice104` folder exist only so this repository can build on its own. They are
not copied into edgeCore, which already provides the real packages.

## Integration

Copy `internal/driver/ice104` into an edgeCore checkout at the same path,
ensure `cmd/main.go` blank-imports `github.com/anviod/IEC-60870-5-104/internal/driver/ice104`,
and configure a channel with protocol `iec60870-5-104`. See
[ICE104_集成指南.md](docs/drivers/ICE104_集成指南.md) for details.

```go
d, ok := driver.GetDriver("iec60870-5-104")
cfg := model.DriverConfig{
    ChannelID: "ch-104-01",
    Protocol:  "iec60870-5-104",
    Config: map[string]any{
        "ip": "192.168.1.10", "port": 2404, "commonAddress": 1,
        "t0": 5, "t1": 15, "t2": 10, "t3": 20, "k": 12, "w": 8,
    },
}
if err := d.Init(cfg); err != nil { /* ... */ }
if err := d.Connect(ctx); err != nil { /* ... */ }
values, err := d.ReadPoints(ctx, []model.Point{{
    ID: "ai-1", Address: "1", Group: "M_ME_NA_1", DataType: "FLOAT",
}})
```

## Build and test

```bash
make all          # vet + short test + smoke build
make build        # build all packages and simulators
make test         # full test suite
make cross        # optional cross-compile matrix
```

## License

See [LICENSE](LICENSE).
