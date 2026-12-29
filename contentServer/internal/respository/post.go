package respository

import (
	"context"
	"errors"
	"fmt"

	"contentserver/internal/domain"
	"contentserver/internal/model"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type PostRepository struct {
}

func NewPostRepository() *PostRepository {
	return &PostRepository{}
}

func (r *PostRepository) ChangeVisibility(ctx context.Context, conn sqlx.SqlConn, postID domain.PostID, apply func(*domain.Post) error) (*domain.PostVisibilityResult, error) {
	if postID.IsZero() {
		return nil, domain.ErrInvalidPostID
	}
	if apply == nil {
		return nil, fmt.Errorf("visibility update callback is nil")
	}
	var result *domain.PostVisibilityResult
	err := conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		txConn := sqlx.NewSqlConnFromSession(session)
		posts := model.NewPostModel(txConn)
		row, err := posts.FindOneForUpdate(ctx, postID.String())
		if errors.Is(err, model.ErrNotFound) {
			return domain.ErrPostNotFound
		}
		if err != nil {
			return err
		}
		post, err := restorePost(row)
		if err != nil {
			return err
		}
		if err := apply(post); err != nil {
			return err
		}
		if post.PostID != postID || post.AuthorID.String() != row.AuthorId || !post.Visibility.Valid() ||
			uint64(post.LifecycleStatus) != row.LifecycleStatus || post.DeletedAt != nil {
			return fmt.Errorf("invalid visibility update callback result")
		}
		if post.Visibility == domain.Visibility(row.Visibility) && post.Version == row.PostVersion {
			result = &domain.PostVisibilityResult{PostID: postID, Visibility: post.Visibility, PostVersion: post.Version, UpdatedAt: row.UpdatedAt}
			return nil
		}
		if post.Version != row.PostVersion+1 {
			return fmt.Errorf("invalid visibility update version")
		}
		updated, err := posts.UpdateVisibility(ctx, postID.String(), row.PostVersion, uint64(post.Visibility), post.UpdatedAt)
		if err != nil {
			return err
		}
		affected, err := updated.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return domain.ErrPostVersionConflict
		}
		if err := model.NewPostCardProjectionModel(txConn).UpdateVisibility(ctx, postID.String(), uint64(post.Visibility), post.Version); err != nil {
			return err
		}
		result = &domain.PostVisibilityResult{PostID: postID, Visibility: post.Visibility, PostVersion: post.Version, UpdatedAt: post.UpdatedAt}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *PostRepository) DeletePost(
	ctx context.Context,
	conn sqlx.SqlConn,
	postID domain.PostID,
	apply func(*domain.Post) error,
) (*domain.PostDeletionResult, error) {
	if postID.IsZero() {
		return nil, domain.ErrInvalidPostID
	}
	if apply == nil {
		return nil, fmt.Errorf("post deletion callback is nil")
	}

	var deleted *domain.PostDeletionResult
	err := conn.TransactCtx(
		ctx,
		func(ctx context.Context, session sqlx.Session) error {
			txConn := sqlx.NewSqlConnFromSession(session)
			postModel := model.NewPostModel(txConn)
			current, err := postModel.FindOneForUpdate(ctx, postID.String())
			if errors.Is(err, model.ErrNotFound) {
				return domain.ErrPostNotFound
			}
			if err != nil {
				return err
			}
			post, err := restorePost(current)
			if err != nil {
				return err
			}
			if err := apply(post); err != nil {
				return err
			}
			if post.PostID != postID || post.AuthorID.String() != current.AuthorId ||
				post.Version != current.PostVersion+1 || post.LifecycleStatus != domain.LifecycleDeleted ||
				post.DeletedAt == nil {
				return fmt.Errorf("invalid post deletion callback result")
			}
			result, err := postModel.UpdateForDelete(
				ctx,
				current.AuthorId,
				postID.String(),
				current.PostVersion,
				*post.DeletedAt,
			)
			if err != nil {
				return err
			}

			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if affected == 0 {
				return domain.ErrPostVersionConflict
			}

			if err := discardPostEdit(ctx, txConn, postID); err != nil {
				return err
			}
			cardModel := model.NewPostCardProjectionModel(txConn)
			if err := cardModel.Delete(ctx, postID.String()); err != nil {
				return err
			}

			deleted = &domain.PostDeletionResult{
				PostID: postID, PostVersion: post.Version, DeletedAt: *post.DeletedAt,
			}
			return nil
		},
	)
	if err != nil {
		return nil, err
	}
	return deleted, nil
}
