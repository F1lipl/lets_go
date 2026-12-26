# interestserver

使用 Go 1.26、go-zero v1.10.3 和 goctl v1.10.2。项目只提供 gRPC 服务，默认以本地直连模式启动。

## 本地运行

在 interestserver 根目录执行以下命令。

```powershell
go run ./rpc -f rpc/etc/interest.yaml
```

- gRPC 地址为 `127.0.0.1:8081`。接口定义见 `rpc/interest.proto`，用户 ID 和帖子 ID 均使用 UUID 字符串，分页游标使用 `uint64`。
- 指标地址为 `http://127.0.0.1:6061/metrics`。
- 需要注册到 etcd 时，启用 `rpc/etc/interest.yaml` 中的 `Etcd` 配置。

## 本地数据库

本地开发与 contentServer 共用 MySQL 实例 `127.0.0.1:3309`。兴趣服务使用独立库 `interest_server`，
点赞与收藏共用 `user_content_interaction` 表，每对用户与帖子只有一行。在 MySQL 客户端执行
`schema/interest.sql` 和 `schema/count_outbox.sql`（按此顺序）可创建缺失的库和表。两个脚本仅用于建表，不搬迁历史数据。

收藏接口根据 MySQL 的受影响行数判断状态是否变化，请保留连接参数默认值 `clientFoundRows=false`。
收藏生效时，同一事务向 `count_outbox` 写入一条计数事件。后续投递器应发送原始 `payload`，成功后写入
`published_at`。当前仅实现事件入库，尚未接入 Kafka 投递器。

`user_id` 和 `content_id` 均为 `BINARY(16)`。goctl 生成的模型使用 Go `string` 承载 UUID 的 16 个原始字节，
调用模型前需转换 RPC 传入的 UUID 文本。手写 SQL 可使用 `UUID_TO_BIN(?)` 和 `BIN_TO_UUID(...)`。

点赞和收藏分别维护状态、最近一次生效时间和版本。未发生的行为时间为 `NULL`、版本为 0。
取消操作保留本行和最近一次生效时间。写入时应只更新对应行为的字段，状态变化时才递增对应版本。
生成的 `Update` 会更新整行，`Delete` 会删除整行。

## 生成代码

在项目根目录重新生成 go-zero 数据库模型。

```powershell
go tool goctl model mysql ddl --src schema/interest.sql --database interest_server --dir rpc/internal/model --style go_zero
```

修改 `rpc/interest.proto` 后，在项目根目录执行以下命令。请确保 `protoc`、`protoc-gen-go` 和 `protoc-gen-go-grpc` 在 PATH 中。

```powershell
Push-Location rpc
go tool goctl rpc protoc interest.proto --go_out=. --go-grpc_out=. --zrpc_out=. --style go_zero
Pop-Location
go mod tidy
go test ./...
```

业务逻辑写在 `rpc/internal/logic`，服务依赖在 `rpc/internal/svc` 中初始化。
