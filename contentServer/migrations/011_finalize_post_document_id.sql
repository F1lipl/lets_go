USE `content_server`;

-- Run after post-document-backfill has verified the external files and with writes stopped.
DROP PROCEDURE IF EXISTS `migrate_011_finalize_post_document_id`;
DELIMITER //
CREATE PROCEDURE `migrate_011_finalize_post_document_id`()
BEGIN
  DECLARE draft_inline, revision_inline BOOLEAN;
  SET draft_inline = EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_draft' AND COLUMN_NAME='document_json');
  SET revision_inline = EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_revision' AND COLUMN_NAME='document_json');
  IF draft_inline THEN
    IF EXISTS (SELECT 1 FROM `post_draft` WHERE document_id IS NULL
      OR document_id <> SHA2(CAST(document_json AS CHAR CHARACTER SET utf8mb4), 256)) THEN
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='Post draft documents must be migrated before removing inline columns';
    END IF;
  END IF;
  IF revision_inline THEN
    IF EXISTS (SELECT 1 FROM `post_revision` WHERE document_id IS NULL
      OR document_id <> SHA2(CAST(document_json AS CHAR CHARACTER SET utf8mb4), 256)) THEN
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='Post revision documents must be migrated before removing inline columns';
    END IF;
  END IF;
  IF draft_inline THEN
    ALTER TABLE `post_draft`
      MODIFY COLUMN `document_id` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
      ADD CONSTRAINT `chk_post_draft_document_id` CHECK (REGEXP_LIKE(`document_id`, '^[0-9a-f]{64}$', 'c')),
      DROP COLUMN `document_schema_version`, DROP COLUMN `document_json`, DROP COLUMN `plain_text`;
  END IF;
  IF revision_inline THEN
    ALTER TABLE `post_revision`
      MODIFY COLUMN `document_id` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
      ADD CONSTRAINT `chk_post_revision_document_id` CHECK (REGEXP_LIKE(`document_id`, '^[0-9a-f]{64}$', 'c')),
      DROP COLUMN `document_schema_version`, DROP COLUMN `document_json`, DROP COLUMN `plain_text`;
  END IF;
END//
DELIMITER ;
CALL `migrate_011_finalize_post_document_id`();
DROP PROCEDURE `migrate_011_finalize_post_document_id`;
