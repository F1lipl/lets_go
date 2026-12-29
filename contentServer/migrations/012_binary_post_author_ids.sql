-- Stop all writers first. MySQL commits DDL independently. VARBINARY(36)
-- preserves the old text and lets a rerun distinguish it from converted rows.
USE content_server;

DROP PROCEDURE IF EXISTS migrate_012;
DROP PROCEDURE IF EXISTS convert_012_id;
DELIMITER //
CREATE PROCEDURE convert_012_id(IN tbl VARCHAR(64), IN col VARCHAR(64), IN apply_change BOOLEAN)
proc: BEGIN
    DECLARE old_type VARCHAR(64);
    DECLARE reason VARCHAR(128);
    SELECT column_type INTO old_type FROM information_schema.columns
      WHERE table_schema = DATABASE() AND table_name = tbl AND column_name = col;

    IF old_type = 'binary(16)' THEN
        LEAVE proc;
    END IF;
    IF old_type IS NULL OR old_type NOT IN ('char(36)', 'varbinary(36)') THEN
        SET reason = CONCAT('Unexpected column type for ', tbl, '.', col);
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = reason;
    END IF;

    IF NOT apply_change THEN
        -- Reject non-canonical text before removing constraints. In particular,
        -- case variants of one UUID must not silently collapse into one ID.
        SET @stmt = CONCAT('SELECT EXISTS(SELECT 1 FROM ', tbl, ' WHERE ',
            IF(old_type = 'varbinary(36)', CONCAT('OCTET_LENGTH(', col, ') <> 16 AND '), ''),
            'NOT REGEXP_LIKE(CONVERT(', col, ' USING latin1), ',
            '''^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'', ''c'')) INTO @bad_id');
        PREPARE q FROM @stmt;
        EXECUTE q;
        DEALLOCATE PREPARE q;
        IF @bad_id THEN
            SET reason = CONCAT('Expected lowercase UUID in ', tbl, '.', col);
            SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = reason;
        END IF;
        LEAVE proc;
    END IF;

    IF old_type = 'char(36)' THEN
        SET @stmt = CONCAT('ALTER TABLE ', tbl, ' MODIFY ', col, ' VARBINARY(36) NOT NULL');
        PREPARE q FROM @stmt;
        EXECUTE q;
        DEALLOCATE PREPARE q;
    END IF;
    SET @stmt = CONCAT('UPDATE ', tbl, ' SET ', col, ' = UUID_TO_BIN(CONVERT(', col, ' USING ascii), 0)',
        IF(tbl = 'post_revision', '', ', updated_at = updated_at'),
        ' WHERE OCTET_LENGTH(', col, ') = 36');
    PREPARE q FROM @stmt;
    EXECUTE q;
    DEALLOCATE PREPARE q;
    SET @stmt = CONCAT('ALTER TABLE ', tbl, ' MODIFY ', col, ' BINARY(16) NOT NULL');
    PREPARE q FROM @stmt;
    EXECUTE q;
    DEALLOCATE PREPARE q;
END//

CREATE PROCEDURE migrate_012()
BEGIN
    CALL convert_012_id('post', 'post_id', FALSE);
    CALL convert_012_id('post', 'author_id', FALSE);
    CALL convert_012_id('post_draft', 'post_id', FALSE);
    CALL convert_012_id('post_revision', 'post_id', FALSE);
    CALL convert_012_id('post_card_projection', 'post_id', FALSE);
    CALL convert_012_id('post_card_projection', 'author_id', FALSE);
    CALL convert_012_id('post_stats', 'post_id', FALSE);

    IF EXISTS (SELECT 1 FROM information_schema.referential_constraints
        WHERE constraint_schema = DATABASE() AND constraint_name = 'fk_post_draft_post') THEN
        ALTER TABLE post_draft DROP FOREIGN KEY fk_post_draft_post;
    END IF;
    IF EXISTS (SELECT 1 FROM information_schema.referential_constraints
        WHERE constraint_schema = DATABASE() AND constraint_name = 'fk_post_revision_post') THEN
        ALTER TABLE post_revision DROP FOREIGN KEY fk_post_revision_post;
    END IF;

    CALL convert_012_id('post', 'post_id', TRUE);
    CALL convert_012_id('post', 'author_id', TRUE);
    CALL convert_012_id('post_draft', 'post_id', TRUE);
    CALL convert_012_id('post_revision', 'post_id', TRUE);
    CALL convert_012_id('post_card_projection', 'post_id', TRUE);
    CALL convert_012_id('post_card_projection', 'author_id', TRUE);
    CALL convert_012_id('post_stats', 'post_id', TRUE);

    ALTER TABLE post_draft ADD CONSTRAINT fk_post_draft_post FOREIGN KEY (post_id) REFERENCES post (post_id);
    ALTER TABLE post_revision ADD CONSTRAINT fk_post_revision_post FOREIGN KEY (post_id) REFERENCES post (post_id);
END//
DELIMITER ;
CALL migrate_012();
DROP PROCEDURE migrate_012;
DROP PROCEDURE convert_012_id;
