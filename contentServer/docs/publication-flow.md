# 发布流程

调用 `POST /api/v1/drafts/:draftId/publish`。首次发布传 `{"expectedDraftVersion":1}`，后续编辑发布同时传 `expectedPostVersion`。首次成功的帖子版本和发布序号都为 1。

1. 先读取草稿的关联信息。新草稿只锁草稿行，编辑稿先锁帖子再锁草稿。锁定后重新检查作者、目标帖子和草稿版本。
2. 首次发布生成独立的帖子 ID。再次发布校验当前帖子版本和 `base_revision_id`，防止覆盖较新的发布版本。
3. 检查封面、资源和话题，写入帖子、发布快照、话题和资源引用、PostPublished 事件，并移除草稿及其资源引用。这些操作在同一个 MySQL 事务内完成，任一步失败都回滚。快照继续使用已保存的 Kvrocks 正文引用。
4. 提交后返回 `postId`、`revisionId`、发布序号和帖子版本。每个 `source_draft_id` 最多生成一个发布版本。重复请求的作者及版本一致时返回原发布结果，不重复产生事件或通知。已删除的帖子返回删除状态。

## 草稿保存约定

发布检查正文图片数量与 usage_type=2 的草稿资源引用数量一致，并检查每条 source_version 与 draft_version 一致。不一致时返回 DraftContentInvalid，不发布缺少资源引用的快照。

当前保留原业务已有的封面必填规则。封面及已登记的正文资源必须属于作者、状态为 ready 且未删除。

其他同时修改 Post、Draft 的操作应保持先 Post 后 Draft 的锁定顺序。资源删除流程应在检查引用和改变资源状态时持有相应资源行锁。

## 事件边界

发布事务写入 outbox 后，Logic 在提交成功时唤醒 EventPipeline 的 Dispatcher；Dispatcher 将 PostPublished 拆分为 post_card delivery，Scheduler 领取任务，Worker 在一个事务里执行 PostCardHandler 并将 delivery 标记完成。进程重启或通知丢失时，定时扫描继续处理数据库中未完成的事件与任务。

PostPublished 的 payload 包含 schemaVersion、postId、authorId、revisionId、revisionNumber、sourceDraftVersion、postVersion、tagNames；发生时间在 occurred_at。
tagNames 是发布时复制的值。消费者必须读取指定 Revision，不得读取后续变化的 Draft。

PostCardHandler 只解析、校验事件并调用 PostCardRepository。Repository 只读取当前 Post 和指定 Revision 的卡片字段，不加载正文；它锁定 Post 行、校验当前发布版本，按 postVersion 避免旧事件覆盖新结果，并在与 delivery 完成标记相同的事务里更新 post_card_projection。过期版本任务标记为 superseded。删除 Post 时，同一事务删除卡片；尚未处理的旧发布事件不能将其重新创建。

当前还没有实现话题检索、搜索、推荐、通知消费者，也没有实现卡片列表及批量读取 API。资源 URL、互动计数、作者资料等需要在读取链路中另行组合；投影只保存内容服务拥有的卡片字段。
删除 outbox 历史前，应确保话题快照等下游数据已经可靠保存。

## 验证

go test ./...

设置 CONTENT_MODEL_TEST_DSN 为独立测试数据库连接后运行：

go test ./internal/logic ./internal/model ./internal/taskhandler -count=1

集成测试覆盖首次发布、再次发布、旧快照保留、版本冲突、作者不符、删除状态、资源未就绪、资源关系缺失、并发发布和 outbox 写入失败的整笔回滚；卡片测试覆盖首次投影、重复投递、旧版本事件和删除后不重建。测试仅清理自己生成的 ID 对应数据。
