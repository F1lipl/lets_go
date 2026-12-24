# interestserver

使用 Go 1.26、go-zero v1.10.3 和 goctl v1.10.2。项目只提供 gRPC 服务，默认以本地直连模式启动。

## 本地运行

在 interestserver 根目录执行以下命令。

```powershell
go run ./rpc -f rpc/etc/interest.yaml
```

- gRPC 地址为 `127.0.0.1:8081`。接口定义见 `rpc/interest.proto`，帖子 ID 使用字符串，用户 ID 和分页游标使用 `uint64`。
- 指标地址为 `http://127.0.0.1:6061/metrics`。
- 需要注册到 etcd 时，启用 `rpc/etc/interest.yaml` 中的 `Etcd` 配置。

## 生成代码

修改 `rpc/interest.proto` 后，在项目根目录执行以下命令。请确保 `protoc`、`protoc-gen-go` 和 `protoc-gen-go-grpc` 在 PATH 中。

```powershell
Push-Location rpc
go tool goctl rpc protoc interest.proto --go_out=. --go-grpc_out=. --zrpc_out=. --style go_zero
Pop-Location
go mod tidy
go test ./...
```

业务逻辑写在 `rpc/internal/logic`，服务依赖在 `rpc/internal/svc` 中初始化。
