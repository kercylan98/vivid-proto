# vivid-proto

[![Go Reference](https://pkg.go.dev/badge/github.com/kercylan98/vivid-proto.svg)](https://pkg.go.dev/github.com/kercylan98/vivid-proto)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

`vivid-proto` 为 [Vivid](https://github.com/kercylan98/vivid) Remoting 提供 Protocol Buffers 消息体编解码器。它实现当前 `vivid.Codec` 的 Reader/Writer 接口；Vivid 负责帧和外层消息路由，本库负责区分 Proto 类型并编码其载荷。

## 安装

```bash
go get github.com/kercylan98/vivid-proto@dev
```

## 使用

业务 `.proto` 生成的 Go 类型需注册到 `protoregistry.GlobalTypes`（标准生成代码会在 `init` 时完成注册）。创建系统时注入 Codec：

```go
c := codec.New()
system := bootstrap.NewActorSystem(
    vivid.WithActorSystemRemoting("0.0.0.0:8080"),
    vivid.WithActorSystemCodec(c),
)
```

经 Remoting 发送的业务消息须实现 `proto.Message`。未经过网络的本地 Actor 消息不受此限制。可使用 `codec.NewWithRegistry` 提供独立的 `*protoregistry.Types`，避免依赖全局注册表；需确保所有会接收相关消息的节点都注册了对应类型。

## 线缆消息体

本 Codec 向 Vivid Writer 依次写入 Proto 完整类型名和 Proto 二进制载荷，两者都使用 Vivid 的 uint32 长度前缀。它不再维护独立的 protobuf wrapper schema。消息类型未知、载荷损坏或非 Proto 消息均返回可定位的错误。

这只定义消息体；Vivid 的 Remoting 仍负责连接、帧和信封。所有节点应运行可互相理解的消息定义，本库不提供跨应用版本的兼容保证。

类型名与载荷计入 Vivid Reader 的累计解码预算。protobuf 解析最多嵌套 64 层，其内部对象分配不由 Reader 完整计量；部署时仍需结合帧大小、可信网络及业务消息设计控制资源。

支持 `Async().Request`、`Async().Task` 续接和 `DeferredReply` 的 Proto 回复。取消或超时只结束等待，不撤销已发出的业务，Codec 不自动重试请求。

## 示例

运行 `go run ./example` 可查看双 ActorSystem 的跨节点 Ask 往返示例。

`go test ./...` 覆盖 Reader/Writer、独立注册表、坏输入、预算、并发使用及真实 TCP 的异步续接与延迟回复。`go vet ./...` 检查示例与包接口；CI 在 Linux 额外运行 race。

## 依赖

- Go 1.27+
- `github.com/kercylan98/vivid`
- `google.golang.org/protobuf`

## 许可证

MIT，见 [LICENSE](LICENSE)。
