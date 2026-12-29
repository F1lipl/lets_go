USE `content_server`;

DROP PROCEDURE IF EXISTS `migrate_010_add_post_document_id`;
DELIMITER //
CREATE PROCEDURE `migrate_010_add_post_document_id`()
BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_draft' AND COLUMN_NAME='document_id') THEN
    ALTER TABLE `post_draft` ADD COLUMN `document_id` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER `cover_crop_style`;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_revision' AND COLUMN_NAME='document_id') THEN
    ALTER TABLE `post_revision` ADD COLUMN `document_id` CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER `cover_crop_style`;
  END IF;
END//
DELIMITER ;
CALL `migrate_010_add_post_document_id`();
DROP PROCEDURE `migrate_010_add_post_document_id`;
