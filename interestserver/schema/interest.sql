-- MySQL 8.0.16+。每个用户对每篇帖子只保留一行，取消操作保留历史时间和版本。
CREATE DATABASE IF NOT EXISTS interest_server
    CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE interest_server;

CREATE TABLE IF NOT EXISTS user_content_interaction (
    id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id          BINARY(16) NOT NULL,
    content_id       BINARY(16) NOT NULL,
    is_liked         TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '1 已点赞，0 未点赞',
    is_favorited     TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '1 已收藏，0 未收藏',
    liked_at         DATETIME(6) NULL DEFAULT NULL COMMENT '最近一次点赞时间，从未点赞为 NULL',
    favorited_at     DATETIME(6) NULL DEFAULT NULL COMMENT '最近一次收藏时间，从未收藏为 NULL',
    like_version     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '点赞状态变化时加一',
    favorite_version BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '收藏状态变化时加一',
    created_at       DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at       DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uk_user_content (user_id, content_id),
    KEY idx_user_likes (user_id, is_liked, liked_at DESC, id DESC),
    KEY idx_user_favorites (user_id, is_favorited, favorited_at DESC, id DESC),
    CONSTRAINT chk_interaction_like CHECK (
        is_liked = 0 OR (is_liked = 1 AND liked_at IS NOT NULL AND like_version > 0)
    ),
    CONSTRAINT chk_interaction_favorite CHECK (
        is_favorited = 0 OR (is_favorited = 1 AND favorited_at IS NOT NULL AND favorite_version > 0)
    )
) ENGINE=InnoDB;
