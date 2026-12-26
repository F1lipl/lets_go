USE interest_server;

CREATE TABLE IF NOT EXISTS count_outbox (
    id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    payload      JSON NOT NULL COMMENT 'countserver CountEvent，重发时沿用原 event_id',
    created_at   DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    published_at DATETIME(6) NULL DEFAULT NULL COMMENT 'NULL 表示待投递',
    PRIMARY KEY (id),
    KEY idx_pending (published_at, id)
) ENGINE=InnoDB;
