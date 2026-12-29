CREATE DATABASE IF NOT EXISTS `content_server`
  CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE `content_server`;

CREATE TABLE IF NOT EXISTS `post` (
  `post_id` BINARY(16) NOT NULL,
  `author_id` BINARY(16) NOT NULL,
  `lifecycle_status` TINYINT UNSIGNED NOT NULL COMMENT '3 published, 4 deleted',
  `visibility` TINYINT UNSIGNED NOT NULL COMMENT '1 public, 2 followers, 3 private',
  `availability_status` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 normal, 2 pending, 3 hidden',
  `published_revision_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `revision_sequence` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'Latest allocated publication number; 0 before first publication',
  `post_version` BIGINT UNSIGNED NOT NULL DEFAULT 1,
  `first_published_at` DATETIME(3) NULL,
  `last_published_at` DATETIME(3) NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `deleted_at` DATETIME(3) NULL,
  PRIMARY KEY (`post_id`),
  KEY `idx_post_author_updated` (`author_id`, `lifecycle_status`, `updated_at`, `post_id`),
  KEY `idx_post_author_created` (`author_id`, `created_at`, `post_id`),
  KEY `idx_post_feed_status` (`lifecycle_status`, `visibility`, `availability_status`, `last_published_at`, `post_id`),
  CONSTRAINT `chk_post_published_state` CHECK (`lifecycle_status` IN (3,4)),
  CONSTRAINT `chk_post_visibility` CHECK (`visibility` BETWEEN 1 AND 3),
  CONSTRAINT `chk_post_availability_status` CHECK (`availability_status` BETWEEN 1 AND 3)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `media_asset` (
  `asset_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `owner_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `storage_provider` VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `bucket_name` VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `object_key` VARCHAR(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `mime_type` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `file_size` BIGINT UNSIGNED NOT NULL,
  `width` INT UNSIGNED NULL,
  `height` INT UNSIGNED NULL,
  `content_hash` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `status` TINYINT UNSIGNED NOT NULL COMMENT '1 uploading, 2 processing, 3 ready, 4 failed, 5 deleted',
  `failure_code` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `deleted_at` DATETIME(3) NULL,
  PRIMARY KEY (`asset_id`),
  UNIQUE KEY `uk_media_storage_object` (`storage_provider`, `bucket_name`, `object_key`),
  KEY `idx_media_owner_status` (`owner_id`, `status`, `created_at`),
  KEY `idx_media_content_hash` (`content_hash`),
  CONSTRAINT `chk_media_asset_status` CHECK (`status` BETWEEN 1 AND 5)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `media_variant` (
  `variant_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `asset_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `variant_type` TINYINT UNSIGNED NOT NULL COMMENT '1 thumbnail, 2 large',
  `object_key` VARCHAR(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `mime_type` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `file_size` BIGINT UNSIGNED NOT NULL,
  `width` INT UNSIGNED NOT NULL,
  `height` INT UNSIGNED NOT NULL,
  `status` TINYINT UNSIGNED NOT NULL COMMENT '1 processing, 2 ready, 3 failed, 4 deleted',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`variant_id`),
  UNIQUE KEY `uk_media_variant_type` (`asset_id`, `variant_type`),
  KEY `idx_media_variant_status` (`status`, `updated_at`),
  CONSTRAINT `fk_media_variant_asset` FOREIGN KEY (`asset_id`) REFERENCES `media_asset` (`asset_id`),
  CONSTRAINT `chk_media_variant_type` CHECK (`variant_type` BETWEEN 1 AND 2),
  CONSTRAINT `chk_media_variant_status` CHECK (`status` BETWEEN 1 AND 4)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `tag` (
  `tag_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `normalized_name` VARCHAR(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  `display_name` VARCHAR(64) NOT NULL,
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 active, 2 hidden, 3 disabled',
  `created_by` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`tag_id`),
  UNIQUE KEY `uk_tag_normalized_name` (`normalized_name`),
  KEY `idx_tag_status_name` (`status`, `normalized_name`),
  CONSTRAINT `chk_tag_status` CHECK (`status` BETWEEN 1 AND 3)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `post_draft` (
  `draft_id` BINARY(16) NOT NULL,
  `author_id` BINARY(16) NOT NULL,
  `post_id` BINARY(16) NULL,
  `base_revision_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `visibility` TINYINT UNSIGNED NOT NULL,
  `draft_version` BIGINT UNSIGNED NOT NULL DEFAULT 1,
  `title` VARCHAR(120) NOT NULL DEFAULT '',
  `summary` VARCHAR(500) NOT NULL DEFAULT '',
  `cover_asset_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `cover_focus_x` DECIMAL(6,5) NULL,
  `cover_focus_y` DECIMAL(6,5) NULL,
  `cover_crop_style` VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  `document_id` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `tag_names_json` JSON NOT NULL,
  `block_count` INT UNSIGNED NOT NULL DEFAULT 0,
  `image_count` INT UNSIGNED NOT NULL DEFAULT 0,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`draft_id`),
  UNIQUE KEY `uk_draft_post` (`post_id`),
  KEY `idx_draft_author_updated` (`author_id`, `updated_at`, `draft_id`),
  CONSTRAINT `chk_draft_origin` CHECK ((`post_id` IS NULL) = (`base_revision_id` IS NULL)),
  CONSTRAINT `chk_draft_visibility` CHECK (`visibility` BETWEEN 1 AND 3),
  KEY `idx_post_draft_document_id` (`document_id`),
  CONSTRAINT `fk_post_draft_post` FOREIGN KEY (`post_id`) REFERENCES `post` (`post_id`),
  CONSTRAINT `fk_post_draft_cover` FOREIGN KEY (`cover_asset_id`) REFERENCES `media_asset` (`asset_id`),
  CONSTRAINT `chk_post_draft_document_id` CHECK (REGEXP_LIKE(`document_id`, '^[0-9a-f]{64}$', 'c')),
  CONSTRAINT `chk_post_draft_focus_x` CHECK (`cover_focus_x` IS NULL OR (`cover_focus_x` BETWEEN 0 AND 1)),
  CONSTRAINT `chk_post_draft_focus_y` CHECK (`cover_focus_y` IS NULL OR (`cover_focus_y` BETWEEN 0 AND 1))
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `post_revision` (
  `revision_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `post_id` BINARY(16) NOT NULL,
  `revision_number` BIGINT UNSIGNED NOT NULL,
  `source_draft_id` BINARY(16) NULL,
  `published_post_version` BIGINT UNSIGNED NULL,
  `source_draft_version` BIGINT UNSIGNED NOT NULL,
  `title` VARCHAR(120) NOT NULL,
  `summary` VARCHAR(500) NOT NULL DEFAULT '',
  `cover_asset_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `cover_focus_x` DECIMAL(6,5) NULL,
  `cover_focus_y` DECIMAL(6,5) NULL,
  `cover_crop_style` VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  `document_id` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `block_count` INT UNSIGNED NOT NULL DEFAULT 0,
  `image_count` INT UNSIGNED NOT NULL DEFAULT 0,
  `published_at` DATETIME(3) NOT NULL,
  PRIMARY KEY (`revision_id`),
  UNIQUE KEY `uk_revision_draft` (`source_draft_id`),
  UNIQUE KEY `uk_post_revision_number` (`post_id`, `revision_number`),
  KEY `idx_post_revision_published` (`post_id`, `published_at`),
  KEY `idx_post_revision_document_id` (`document_id`),
  CONSTRAINT `fk_post_revision_post` FOREIGN KEY (`post_id`) REFERENCES `post` (`post_id`),
  CONSTRAINT `fk_post_revision_cover` FOREIGN KEY (`cover_asset_id`) REFERENCES `media_asset` (`asset_id`),
  CONSTRAINT `chk_post_revision_document_id` CHECK (REGEXP_LIKE(`document_id`, '^[0-9a-f]{64}$', 'c')),
  CONSTRAINT `chk_post_revision_focus_x` CHECK (`cover_focus_x` IS NULL OR (`cover_focus_x` BETWEEN 0 AND 1)),
  CONSTRAINT `chk_post_revision_focus_y` CHECK (`cover_focus_y` IS NULL OR (`cover_focus_y` BETWEEN 0 AND 1))
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `post_revision_tag` (
  `revision_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `tag_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `tag_name_snapshot` VARCHAR(64) NOT NULL,
  `sort_order` SMALLINT UNSIGNED NOT NULL,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`revision_id`, `tag_id`),
  UNIQUE KEY `uk_revision_tag_order` (`revision_id`, `sort_order`),
  KEY `idx_revision_tag_lookup` (`tag_id`, `revision_id`),
  KEY `idx_tag_created` (`tag_id`, `created_at`, `revision_id`),
  CONSTRAINT `fk_revision_tag_revision` FOREIGN KEY (`revision_id`) REFERENCES `post_revision` (`revision_id`),
  CONSTRAINT `fk_revision_tag_tag` FOREIGN KEY (`tag_id`) REFERENCES `tag` (`tag_id`)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `post_card_projection` (
  `post_id` BINARY(16) NOT NULL,
  `revision_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `author_id` BINARY(16) NOT NULL,
  `title` VARCHAR(120) NOT NULL,
  `summary` VARCHAR(500) NOT NULL DEFAULT '',
  `cover_asset_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `visibility` TINYINT UNSIGNED NOT NULL,
  `availability_status` TINYINT UNSIGNED NOT NULL,
  `published_at` DATETIME(3) NOT NULL,
  `source_post_version` BIGINT UNSIGNED NOT NULL,
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`post_id`),
  KEY `idx_card_feed` (`visibility`, `availability_status`, `published_at`, `post_id`),
  KEY `idx_card_author` (`author_id`, `published_at`, `post_id`),
  KEY `idx_card_revision` (`revision_id`)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `post_stats` (
  `post_id` BINARY(16) NOT NULL,
  `like_count` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `favorite_count` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `comment_count` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `view_count` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `source_version` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`post_id`)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `author_state_projection` (
  `user_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `state` TINYINT UNSIGNED NOT NULL COMMENT '1 active, 2 restricted, 3 disabled',
  `source_version` BIGINT UNSIGNED NOT NULL,
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`user_id`),
  CONSTRAINT `chk_author_state` CHECK (`state` BETWEEN 1 AND 3)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `content_asset_ref` (
  `owner_type` TINYINT UNSIGNED NOT NULL COMMENT '1 draft, 2 revision',
  `owner_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `usage_type` TINYINT UNSIGNED NOT NULL COMMENT '1 cover, 2 block',
  `block_id` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  `asset_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `sort_order` INT UNSIGNED NOT NULL DEFAULT 0,
  `source_version` BIGINT UNSIGNED NOT NULL,
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`owner_type`, `owner_id`, `usage_type`, `block_id`, `sort_order`),
  KEY `idx_content_asset_ref_asset` (`asset_id`, `owner_type`, `owner_id`),
  CONSTRAINT `chk_content_asset_owner_type` CHECK (`owner_type` BETWEEN 1 AND 2),
  CONSTRAINT `chk_content_asset_usage_type` CHECK (`usage_type` BETWEEN 1 AND 2)
) ENGINE=InnoDB COMMENT='Rebuildable projection extracted from the stored document';

CREATE TABLE IF NOT EXISTS `outbox_event` (
  `event_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `aggregate_type` VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `aggregate_id` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `event_type` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `payload_json` JSON NOT NULL,
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 pending dispatch, 2 reserved, 3 dispatched, 4 dispatch failed',
  `attempt_count` INT UNSIGNED NOT NULL DEFAULT 0,
  `next_attempt_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `occurred_at` DATETIME(3) NOT NULL,
  `published_at` DATETIME(3) NULL COMMENT 'Fan-out committed at; does not mean all consumers completed',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`event_id`),
  KEY `idx_outbox_dispatch` (`status`, `next_attempt_at`, `event_id`),
  KEY `idx_outbox_aggregate` (`aggregate_type`, `aggregate_id`, `occurred_at`),
  CONSTRAINT `chk_outbox_status` CHECK (`status` BETWEEN 1 AND 4)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `inbox_event` (
  `consumer_name` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `event_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `event_type` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 processing, 2 processed, 3 failed, 4 superseded',
  `attempt_count` INT UNSIGNED NOT NULL DEFAULT 0,
  `payload_json` JSON NOT NULL,
  `received_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `processed_at` DATETIME(3) NULL,
  `last_error` VARCHAR(500) NOT NULL DEFAULT '',
  PRIMARY KEY (`consumer_name`, `event_id`),
  KEY `idx_inbox_recovery` (`consumer_name`, `status`, `received_at`),
  CONSTRAINT `chk_inbox_status` CHECK (`status` BETWEEN 1 AND 4)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS `event_delivery` (
  `event_id` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `consumer_name` VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `status` TINYINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '1 pending, 2 processing, 3 succeeded, 4 superseded, 5 failed',
  `attempt_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'Increment on every claim; an expired task increments again only when re-claimed',
  `max_attempts` INT UNSIGNED NOT NULL DEFAULT 10,
  `next_attempt_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `claim_token` CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  `locked_until` DATETIME(3) NULL,
  `last_error` VARCHAR(1000) NOT NULL DEFAULT '',
  `completed_at` DATETIME(3) NULL COMMENT 'Terminal time for succeeded, superseded or failed',
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`event_id`, `consumer_name`),
  KEY `idx_delivery_ready` (`status`, `next_attempt_at`, `event_id`, `consumer_name`),
  KEY `idx_delivery_consumer_ready` (`consumer_name`, `status`, `next_attempt_at`, `event_id`),
  KEY `idx_delivery_expired` (`status`, `locked_until`, `event_id`, `consumer_name`),
  KEY `idx_delivery_completed` (`status`, `completed_at`),
  CONSTRAINT `fk_delivery_event` FOREIGN KEY (`event_id`) REFERENCES `outbox_event` (`event_id`) ON DELETE RESTRICT,
  CONSTRAINT `chk_delivery_status` CHECK (`status` BETWEEN 1 AND 5),
  CONSTRAINT `chk_delivery_attempts` CHECK (`max_attempts` > 0),
  CONSTRAINT `chk_delivery_claim` CHECK (
    (`status` = 2 AND `claim_token` IS NOT NULL AND `locked_until` IS NOT NULL)
    OR (`status` <> 2 AND `claim_token` IS NULL AND `locked_until` IS NULL)
  ),
  CONSTRAINT `chk_delivery_completion` CHECK (
    (`status` IN (3,4,5) AND `completed_at` IS NOT NULL)
    OR (`status` IN (1,2) AND `completed_at` IS NULL)
  )
) ENGINE=InnoDB COMMENT='One durable task per event and consumer; payload is stored in outbox_event';
