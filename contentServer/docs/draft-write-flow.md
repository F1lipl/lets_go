# 创建、保存和放弃草稿

所有接口使用 `/api/v1` 前缀。草稿有自己的 UUIDv7。新草稿的 `post_id` 和 `base_revision_id` 均为空，作者可以同时保存多份。已发布帖子至多关联一份编辑草稿。

| 操作 | 接口 | 参数与返回值 |
| --- | --- | --- |
| 新建草稿 | `POST /drafts` | 传入 `visibility`、`document` 和可选的标题、摘要、封面、话题。返回 `draftId` 和初始 `draftVersion=1` |
| 编辑已发布帖子 | `POST /posts/:postId/draft` | 传入 `expectedPostVersion`，复制当前发布版本；已有草稿时返回原草稿 ID 和版本 |
| 获取草稿 | `GET /drafts/:draftId` | 返回正文、元数据和版本。新草稿的 `postId` 为空字符串、`postVersion` 为 0。编辑稿包含来源 `baseRevisionId` 和当前帖子版本 |
| 保存草稿 | `PUT /drafts/:draftId` | 传入 `expectedDraftVersion` 和完整内容。成功时草稿版本加 1 |
| 放弃草稿 | `DELETE /drafts/:draftId?expectedDraftVersion=2` | 只移除指定版本的草稿和草稿资源引用。已发布版本保持不变 |
| 发布草稿 | `POST /drafts/:draftId/publish` | 必传 `expectedDraftVersion`。首次发布可省略 `expectedPostVersion`，编辑稿须传当前帖子版本 |
| 作者草稿箱 | `GET /me/posts?status=draft` | 包含新草稿和编辑稿，按草稿更新时间及草稿 ID 倒序分页 |
| 作者帖子列表 | `GET /me/posts` | 按帖子创建时间及帖子 ID 倒序，标题、摘要和封面取已发布版本 |

## 保存和编辑

保存时会覆盖标题、摘要、封面、正文和话题，缺省的可选内容按空值处理。新草稿可用 `visibility` 修改首次发布的可见范围，省略则保持原值。编辑稿沿用线上帖子的可见范围，修改可见范围请走 `PUT /posts/:postId/visibility`。

正文在校验后先写入 Kvrocks，MySQL 事务只更新草稿元数据和资源引用。条件更新同时校验作者、草稿 ID 和草稿版本。冲突时先保留本地编辑，再重新读取草稿处理差异。首次创建草稿没有独立的请求去重标识，重复提交创建请求会生成多份草稿。

编辑已发布帖子时复用当前版本的正文引用，复制封面、话题和图片引用。编辑稿只要存在，作者帖子列表就会返回 `hasUnpublishedChanges=true` 和关联的 `draftId`，即使刚打开编辑尚未修改。放弃编辑不改变帖子版本。删除帖子会一起移除当前编辑稿，保留历史版本。

## 从 013 升级

停写后执行 `scripts/migrate-content-db.ps1 -Through 014`。旧草稿沿用原来的 ID 作为草稿 ID，保留现有图片引用。迁移移除未发布的占位帖子、已删除帖子的草稿和已发布的重复草稿，保留尚未发布的编辑内容。升级后重新获取列表，旧列表游标不可复用。发布重试仅适用于 014 之后生成的发布记录。
