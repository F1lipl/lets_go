USE `content_server`;

-- A draft and multiple revisions may reference the same Kvrocks document.
DROP PROCEDURE IF EXISTS `migrate_013_add_document_reference_indexes`;
DELIMITER //
CREATE PROCEDURE `migrate_013_add_document_reference_indexes`()
BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_draft'
      AND INDEX_NAME='idx_post_draft_document_id') THEN
    ALTER TABLE `post_draft`
      ADD INDEX `idx_post_draft_document_id` (`document_id`);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_revision'
      AND INDEX_NAME='idx_post_revision_document_id') THEN
    ALTER TABLE `post_revision`
      ADD INDEX `idx_post_revision_document_id` (`document_id`);
  END IF;
END//
DELIMITER ;
CALL `migrate_013_add_document_reference_indexes`();
DROP PROCEDURE `migrate_013_add_document_reference_indexes`;
