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
点赞、取消点赞、收藏和取消收藏生效时，同一事务向 `count_outbox` 写入一条计数事件。

`user_id` 和 `content_id` 均为 `BINARY(16)`。goctl 生成的模型使用 Go `string` 承载 UUID 的 16 个原始字节，
调用模型前需转换 RPC 传入的 UUID 文本。手写 SQL 可使用 `UUID_TO_BIN(?)` 和 `BIN_TO_UUID(...)`。

点赞和收藏分别维护状态、最近一次生效时间和版本。未发生的行为时间为 `NULL`、版本为 0。
取消操作保留本行和最近一次生效时间。写入时应只更新对应行为的字段，状态变化时才递增对应版本。
生成的 `Update` 会更新整行，`Delete` 会删除整行。

## 运行 Outbox Relay

在项目根目录单独启动 Relay。启动前确认 MySQL 和 Kafka 已运行，Kafka 中已有 `content_count_event` 主题。

```powershell
go run ./relay -f relay/etc/relay.yaml
```

Relay 读取 `relay/etc/relay.yaml`，沿用现有 MySQL 配置。除 Canal 读取增量变更外，还需要能查询
`count_outbox` 和更新 `published_at`。同一库只运行一个投递实例，使用 MySQL 命名锁协调。

1. 启动时读取积压的待投递行。Canal 收到 INSERT 后唤醒调度协程，连续通知可以合并。每 10 秒再扫描一次以补偿漏通知。
2. 调度协程通过 `(published_at, id)` 索引分页读取未确认行，跳过正在处理的 ID。按 `content_id` 分给 8 个协程，每个队列容量为 256。
3. 同一分片按入队顺序向 Kafka 投递原始 payload。Kafka 确认后，每满 100 条或每 100ms 批量回写一次。退出时刷新尾批。
4. 投递和回写分别退避重试，耗尽时结束本轮并自动重建。回写重试期间不会再次投递。若数据格式有误，按日志中的行 ID 修正后才能继续处理。

该流程允许重复投递。Kafka 已确认而 MySQL 尚未记录成功时，重启会沿用原 `event_id` 重发。
下游去重时间应覆盖可能的重放间隔。并发事务的自增 ID 不能代表严格的提交顺序。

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
