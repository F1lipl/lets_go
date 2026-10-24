USE `content_server`;

DROP PROCEDURE IF EXISTS `migrate_009_add_post_list_indexes`;
DELIMITER //
CREATE PROCEDURE `migrate_009_add_post_list_indexes`()
BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_revision_tag' AND INDEX_NAME='idx_tag_created') THEN
    ALTER TABLE `post_revision_tag` ADD INDEX `idx_tag_created` (`tag_id`,`created_at`,`revision_id`);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post' AND INDEX_NAME='idx_post_author_created') THEN
    ALTER TABLE `post` ADD INDEX `idx_post_author_created` (`author_id`,`created_at`,`post_id`);
  END IF;
  IF NOT EXISTS (SELECT 1 FROM information_schema.STATISTICS
    WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='post_card_projection' AND INDEX_NAME='idx_card_revision') THEN
    ALTER TABLE `post_card_projection` ADD INDEX `idx_card_revision` (`revision_id`);
  END IF;
END//
DELIMITER ;
CALL `migrate_009_add_post_list_indexes`();
DROP PROCEDURE `migrate_009_add_post_list_indexes`;
