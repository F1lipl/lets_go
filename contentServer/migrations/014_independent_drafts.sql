USE content_server;

-- Stop writers first. Old draft IDs remain valid as asset owner IDs.
-- Abort before DDL for unfinished publications or missing source rows.
CREATE TEMPORARY TABLE draft_preflight (ok TINYINT NOT NULL CHECK (ok=1));
INSERT INTO draft_preflight
SELECT NOT EXISTS (
  SELECT 1 FROM post p
  LEFT JOIN post_draft d ON d.post_id=p.post_id
  LEFT JOIN post_revision r ON r.revision_id=p.published_revision_id AND r.post_id=p.post_id
  WHERE p.lifecycle_status=2
     OR (p.lifecycle_status=1 AND (d.post_id IS NULL OR p.published_revision_id IS NOT NULL))
     OR (p.lifecycle_status=3 AND r.revision_id IS NULL)
);
DROP TEMPORARY TABLE draft_preflight;

ALTER TABLE post_draft
  DROP FOREIGN KEY fk_post_draft_post,
  ADD draft_id BINARY(16) NULL FIRST,
  ADD author_id BINARY(16) NULL AFTER draft_id,
  ADD base_revision_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER post_id,
  ADD visibility TINYINT UNSIGNED NULL AFTER base_revision_id;

UPDATE post_draft d JOIN post p ON p.post_id=d.post_id
SET d.draft_id=d.post_id, d.author_id=p.author_id, d.visibility=p.visibility,
    d.base_revision_id=p.published_revision_id, d.updated_at=d.updated_at;

ALTER TABLE post_draft
  DROP PRIMARY KEY, MODIFY draft_id BINARY(16) NOT NULL,
  MODIFY author_id BINARY(16) NOT NULL, MODIFY visibility TINYINT UNSIGNED NOT NULL,
  MODIFY post_id BINARY(16) NULL, ADD PRIMARY KEY (draft_id),
  ADD UNIQUE KEY uk_draft_post (post_id),
  ADD KEY idx_draft_author_updated (author_id,updated_at,draft_id),
  ADD CONSTRAINT fk_post_draft_post FOREIGN KEY (post_id) REFERENCES post(post_id),
  ADD CONSTRAINT chk_draft_visibility CHECK (visibility BETWEEN 1 AND 3);

ALTER TABLE post_revision
  ADD source_draft_id BINARY(16) NULL AFTER revision_number,
  ADD published_post_version BIGINT UNSIGNED NULL AFTER source_draft_id,
  ADD UNIQUE KEY uk_revision_draft (source_draft_id);

START TRANSACTION;
-- Retire deleted copies and copies already published at exactly this version.
DELETE d, a FROM post_draft d
JOIN post p ON p.post_id=d.post_id
LEFT JOIN post_revision r ON r.revision_id=p.published_revision_id
LEFT JOIN content_asset_ref a ON a.owner_type=1 AND a.owner_id=BIN_TO_UUID(d.draft_id)
WHERE p.lifecycle_status=4 OR (p.lifecycle_status=3 AND d.draft_version=r.source_draft_version
  AND d.document_id=r.document_id AND BINARY d.title=BINARY r.title AND BINARY d.summary=BINARY r.summary
  AND d.cover_asset_id <=> r.cover_asset_id AND d.cover_focus_x <=> r.cover_focus_x
  AND d.cover_focus_y <=> r.cover_focus_y AND d.cover_crop_style=r.cover_crop_style);

UPDATE post_draft d JOIN post p ON p.post_id=d.post_id
SET d.post_id=NULL, d.updated_at=d.updated_at WHERE p.lifecycle_status=1;
DELETE p FROM post p JOIN post_draft d ON d.draft_id=p.post_id
WHERE p.lifecycle_status=1 AND d.post_id IS NULL;
COMMIT;

ALTER TABLE post_draft ADD CONSTRAINT chk_draft_origin
  CHECK ((post_id IS NULL) = (base_revision_id IS NULL));

ALTER TABLE post
  DROP CHECK chk_post_lifecycle_status,
  MODIFY lifecycle_status TINYINT UNSIGNED NOT NULL COMMENT '3 published, 4 deleted',
  ADD CONSTRAINT chk_post_published_state CHECK (lifecycle_status IN (3,4));
