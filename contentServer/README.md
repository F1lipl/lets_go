# contentServer

基于 go-zero 的 REST 服务基础工程。

## 启动

```powershell
$env:CONTENT_DB_DSN = '<内容服务专用账号>:<口令>@tcp(127.0.0.1:3309)/content_server?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai&timeout=5s&readTimeout=3s&writeTimeout=3s'
$env:CONTENT_ACCESS_SECRET = '<与用户服务一致的签发配置>'
docker compose up -d --wait kvrocks
go run . -f etc/content-api.yaml
```

`CONTENT_DB_DSN` 必须指向内容服务自己的 MySQL 实例和 `content_server`
数据库。不要填写用户服务的 `user_server` 连接地址；生产环境还应为内容服务使用独立数据库账号。

服务默认监听 `8889` 端口，可用下面的地址检查运行状态：

```text
GET http://localhost:8889/api/v1/health
```

预期响应：

```json
{"status":"ok"}
```

## 开发命令

```powershell
# 重新生成 API 代码
go tool goctl api go --api api/content.api --dir . --style go_zero

# 整理依赖
go mod tidy

# 运行测试
go test ./...

# 编译
go build -o bin/contentserver.exe .
```

接口定义位于 `api/content.api`，服务配置位于 `etc/content-api.yaml`。

## 内容与旅行方案拆分

ContentServer 仅管理普通图文帖子。旅行方案、地点节点、交通路线及节点说明由
TripServer 独立管理。内容服务没有路线引用，不需要旅行服务参与保存或发布。
当前仍以图片和文本为 MVP；本次没有增加视频上传或处理功能。

接口契约版本为 4.2，URL 前缀仍为 /api/v1。以下是破坏性调整，调用方需要同时更新：

- 删除创建、解除路线草稿的两个 /posts/:postId/route-draft 接口。
- 创建、保存、详情和卡片移除 presentationMode、hasRoute、route 等字段。
- 发布只检查 expectedPostVersion、expectedDraftVersion，不再接收 expectedRouteVersion。
- ContentBlock 保留 blockId、parentBlockId、blockType、sortOrder、title、text、assetIds；
  删除 placeId、bindings。parentBlockId 表示正文内部嵌套，与行程节点无关。
- 帖子列表删除 placeId 筛选，保留话题筛选和分页。
- 保存草稿删除 saveRequestId；使用 draftId + expectedDraftVersion 做条件更新。
  旧版本重试与其他编辑导致的冲突统一返回 DraftVersionConflict（800302 / HTTP 409）。
  客户端保留本地编辑内容，重新获取草稿后再处理冲突，不自动替换版本号覆盖。
- 创建、发布、可见性修改、删除和图片操作不再接收业务 requestId；
  Post 和草稿更新使用对应的 expectedVersion，图片状态变化使用当前状态作为更新条件。
- 响应信封里的 requestId 由服务端生成，只用于定位一次调用，不参与业务判断。

保存草稿在同一事务中按预期版本更新草稿并维护图片引用。
受影响行数为零时，返回相应的业务错误。
goctl 默认生成的 Model.Update 仅按主键更新，不具备这个条件检查，
不能直接用它实现草稿的版本并发控制。

迁移 014 将草稿和已发布帖子拆开。创建、读写和发布草稿统一使用 `/api/v1/drafts` 下的接口，旧的 `POST /posts` 和按帖子 ID 保存、发布的入口已移除。
新草稿没有帖子 ID，首次发布成功后返回 `postId`。编辑已发布帖子使用 `POST /api/v1/posts/:postId/draft`，同一帖子最多保留一份编辑草稿。
详见[草稿接口](docs/draft-write-flow.md)和[发布流程](docs/publication-flow.md)。

post、post_draft、post_revision 分别承担帖子生命周期、当前编辑内容和发布版本职责。
`post_draft.document_id` 和 `post_revision.document_id` 指向 Kvrocks 中的正文 JSON。
ID 由正文内容计算，键名为 `document:<document_id>`，值是完整的 JSON 字符串，无过期时间。
编辑产生新的正文引用，发布版本沿用发布时的引用。接口仍收发原有的正文 JSON。
迁移 013 在草稿表和发布版本表各自的 `document_id` 上建立非唯一索引。
同一份正文可以被多个版本共用。清理正文前可按该 ID 反查两张表中的引用。

## 正文存储

本地使用 Apache Kvrocks 2.17.0，连接配置在 `etc/content-api.yaml` 的 `Kvrocks` 段。
正文使用 `127.0.0.1:6666`，原 Redis 仍使用 `6379`。Compose 将数据写入名为
`contentserver_kvrocks-data` 的 Docker 卷，开启 WAL 和同步写盘。停止服务时保留该卷。
在 contentServer 根目录可使用以下命令检查运行状态和正文读写。

```powershell
docker compose ps kvrocks
docker compose exec -T kvrocks redis-cli -p 6666 PING
$env:CONTENT_KVROCKS_TEST = '1'
go test -count=1 ./internal/documentstore
```

需要停机时运行 `docker compose stop kvrocks`，恢复时运行 `docker compose up -d --wait kvrocks`。

新安装无需设置 `CONTENT_DOCUMENT_ROOT`。有旧正文时，将其设为原目录的绝对路径。
Kvrocks 缺少某个键时，服务从旧目录读取并验证原文件，写入 Kvrocks 后再次读取核对。
旧目录中的文件保持原样。连接失败或读到不匹配的正文时返回错误。
可运行 `go run ./cmd/post-document-backfill -f etc/content-api.yaml` 迁移所有被引用的历史正文。
取消目录配置后再运行一次该命令，确认所有引用均可独立读取再退役旧目录。
仅使用旧目录的部署可保留原配置。启用 Kvrocks 后新增的正文不会同步写回旧目录。

正式部署应让所有实例访问同一份正文数据。当前 Compose 是本地单实例，需另行安排备份和恢复演练。

## 数据库迁移与 Model

`schema/content.sql` 是当前最终表结构快照，供审阅和对比；实际安装和升级统一运行迁移脚本：

```powershell
./scripts/start-content-mysql.ps1
./scripts/migrate-content-db.ps1 -Through 010
go run ./cmd/post-document-backfill
./scripts/migrate-content-db.ps1
./scripts/generate-content-models.ps1
```

历史 001、002 保留原样，003_detach_trip.sql 删除 post_draft、post_revision、
post_card_projection 的路线列与展示模式，并删除 post_revision_place。
其余 13 张业务表保留。schema_migration 是额外的迁移记录表，不属于业务领域。
004_remove_draft_save_request_id.sql 删除 post_draft.last_save_request_id，
保留草稿内容和 draft_version；已有请求标识只在迁移前备份中保留。
005_remove_operation_request_ids.sql 删除 post.create_request_id、
post_revision.publish_request_id、media_asset.upload_request_id 及对应唯一索引。
已移除错误码的数字继续保留，不能分配给其他含义。

迁移脚本在执行前备份到 .runtime/mysql/backups，记录文件名称和校验值；
重复执行会跳过已完成的迁移，不会重新添加旧字段。
执行迁移时应停止内容写入，并且只运行一个迁移进程。
正文迁移期间保持旧服务停止，搬运命令和新版服务使用相同的正文存储配置。
010 加入引用列，搬运命令将旧 JSON 写入正文存储并读回核对后填充引用，
011 检查引用与旧正文内容一致后才移除三个旧正文列。安装空库时搬运会处理零条记录。

012 将 5 张表中的 `post_id` 和 `author_id` 转为 `BINARY(16)`。迁移期间保持停写，
等两条外键恢复后再启动新版服务。旧 ID 需为带连字符的小写 UUID，格式异常会在移除外键前报错。
中途停止后可重新执行迁移脚本。接口、事件和模型仍使用 UUID 字符串，`revision_id` 保持原类型。
UUIDv7 保留原始字节顺序。手动查询时可以这样写：

```sql
SELECT BIN_TO_UUID(post_id) AS post_id, BIN_TO_UUID(author_id) AS author_id
FROM post
WHERE post_id = UUID_TO_BIN('019568ac-6d00-7890-8abc-ffffffff0011');
```

备份时配套保存 MySQL 和 Kvrocks 数据，迁移期间还应保留原正文目录。保存冲突或写库失败可能留下无引用的正文，
清理前需要同时检查草稿和发布历史的引用。
MySQL 表结构操作逐步提交；003 支持中断后重试，不能依靠事务整体撤销。

003 面向当前空库：如果受影响的表已有内容，会停止执行。
已有作品必须先明确导出、转换和正文 JSON 中旧节点绑定的处理方案，
不能直接丢弃字段。恢复时停止写入，将备份先恢复到独立实例核对，
再切回配套旧版代码与数据库；备份后的新增数据需要另行处理。

可选的数据库集成测试：

```powershell
$env:CONTENT_MODEL_TEST_DSN = $env:CONTENT_DB_DSN
go test ./internal/model -run TestContentModelsAgainstMySQL -count=1
```

测试验证迁移后的字段及草稿、发布版本、卡片的实际读写，测试数据全部通过事务回滚。

## 业务响应约定

业务接口统一返回一个信封，具体业务字段只出现在 `data` 中：

```json
{
  "errorCode": 0,
  "message": "操作成功",
  "data": {},
  "requestId": ""
}
```

分层约定：

- `internal/logic` 只返回对应的 `*Data` 和 `error`，不组装响应码或提示文本。
- `internal/handler` 解析请求并调用 `writeBusinessResponse`。
- `internal/httpresponse` 统一生成成功或失败回包，并完成 HTTP 状态映射。
- 新增业务接口时必须分别定义 `XxxData` 和 `XxxResponse`；运行状态接口不使用业务信封。
