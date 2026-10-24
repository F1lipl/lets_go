package respository

import (
	"contentserver/internal/domain"
	"contentserver/internal/model"
	"context"
	"errors"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

// TagRepository owns topic reads, independently of the posts carrying a topic.
type TagRepository struct{}

func NewTagRepository() *TagRepository { return &TagRepository{} }

func (r *TagRepository) FindTag(ctx context.Context, conn sqlx.SqlConn, id string) (*domain.Tag, error) {
	row, err := model.NewTagModel(conn).FindOne(ctx, id)
	if errors.Is(err, model.ErrNotFound) {
		return nil, domain.ErrTagNotFound
	}
	if err != nil {
		return nil, err
	}
	return &domain.Tag{ID: row.TagId, Name: row.DisplayName, Status: row.Status}, nil
}

func (r *TagRepository) SearchTags(ctx context.Context, conn sqlx.SqlConn, prefix string, limit int) ([]domain.Tag, error) {
	rows, err := model.NewTagModel(conn).SearchActive(ctx, prefix, limit)
	if err != nil {
		return nil, err
	}
	tags := make([]domain.Tag, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, domain.Tag{ID: row.TagId, Name: row.DisplayName, Status: row.Status})
	}
	return tags, nil
}
