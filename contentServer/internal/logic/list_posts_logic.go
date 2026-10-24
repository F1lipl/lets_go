// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"contentserver/internal/domain"
	"contentserver/internal/ecode"
	"contentserver/internal/respository"
	"contentserver/internal/svc"
	"contentserver/internal/types"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type ListPostsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewListPostsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListPostsLogic {
	return &ListPostsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ListPostsLogic) ListPosts(req *types.ListPostsRequest) (*types.ListPostsData, error) {
	if req == nil {
		return nil, ecode.New(ecode.InvalidRequest)
	}
	limit, err := pageLimit(req.Limit, 30)
	if err != nil {
		return nil, err
	}
	repo := respository.NewPostRepository()
	scope, filter := "public", ""
	if req.TagId != "" {
		id, err := uuid.Parse(req.TagId)
		if err != nil || id == uuid.Nil {
			return nil, ecode.New(ecode.InvalidTagID)
		}
		filter, scope = id.String(), "tag"
	}
	after, err := decodePostCursor(req.Cursor, scope, filter)
	if err != nil {
		return nil, err
	}
	var cards []domain.PostCard
	data := &types.ListPostsData{Items: []types.PublishedPostCard{}}
	if scope == "tag" {
		tag, err := respository.NewTagRepository().FindTag(l.ctx, l.svcCtx.DB, filter)
		if err != nil {
			return nil, err
		}
		if !tag.Available() {
			return nil, domain.ErrTagUnavailable
		}
		cards, data.NextCursor, data.HasMore, err = readTagCards(l.ctx, repo, l.svcCtx.DB, filter, after, limit)
		if err != nil {
			return nil, err
		}
	} else {
		cards, err = repo.ListPublicCards(l.ctx, l.svcCtx.DB, after, limit+1)
		if err != nil {
			return nil, err
		}
		data.HasMore = len(cards) > limit
		if data.HasMore {
			cards = cards[:limit]
			last := cards[len(cards)-1]
			data.NextCursor = encodePostCursor(scope, filter, domain.PostListPosition{At: last.PublishedAt, ID: last.PostID.String()})
		}
	}
	data.Items, err = publishedCardViews(l.ctx, repo, l.svcCtx.DB, cards, supplementLookupTimeout(l.svcCtx.Config.PostSupplementLookupTimeoutMs))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Topic membership is indexed by immutable revision ID. Current cards are
// fetched in batches, so old revisions never bring a post back into the topic.
// A bounded scan returns a continuation even if a batch contains no current cards.
func readTagCards(ctx context.Context, repo *respository.PostRepository, conn sqlx.SqlConn, tagID string, after domain.PostListPosition, limit int) ([]domain.PostCard, string, bool, error) {
	const chunkSize, maxCandidates = 60, 600
	cards := make([]domain.PostCard, 0, limit+1)
	var lastReturned domain.PostListPosition
	for scanned := 0; scanned < maxCandidates; {
		keys, err := repo.ListTagRevisionKeys(ctx, conn, tagID, after, chunkSize)
		if err != nil {
			return nil, "", false, err
		}
		if len(keys) == 0 {
			return cards, "", false, nil
		}
		ids := make([]string, 0, len(keys))
		for _, key := range keys {
			ids = append(ids, key.ID)
		}
		current, err := repo.FindPublicCardsByIDs(ctx, conn, ids, true)
		if err != nil {
			return nil, "", false, err
		}
		byRevision := make(map[string]domain.PostCard, len(current))
		for _, card := range current {
			byRevision[card.RevisionID.String()] = card
		}
		for _, key := range keys {
			if card, ok := byRevision[key.ID]; ok && card.IsPublic() {
				cards = append(cards, card)
				if len(cards) > limit {
					return cards[:limit], encodePostCursor("tag", tagID, lastReturned), true, nil
				}
				lastReturned = key
			}
		}
		scanned += len(keys)
		after = keys[len(keys)-1]
		if len(keys) < chunkSize {
			return cards, "", false, nil
		}
	}
	return cards, encodePostCursor("tag", tagID, after), true, nil
}
