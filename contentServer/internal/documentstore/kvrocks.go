package documentstore

import (
	"context"
	"errors"
	"fmt"
	"os"

	"contentserver/internal/domain"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

const documentPrefix = "document:"

type Kvrocks struct {
	client *redis.Redis
	legacy *Directory
}

// Open 兼容旧的纯目录配置。启用 Kvrocks 后，旧目录只用来读取尚未迁移的正文。
func Open(cfg *redis.RedisConf, root string) (Store, error) {
	if cfg == nil {
		return NewDirectory(root)
	}
	var legacy *Directory
	if root != "" {
		dir, err := NewDirectory(root)
		if err != nil {
			return nil, err
		}
		legacy = dir
	}
	client, err := redis.NewRedis(*cfg)
	if err != nil {
		return nil, fmt.Errorf("open Kvrocks: %w", err)
	}
	return &Kvrocks{client: client, legacy: legacy}, nil
}

func (s *Kvrocks) Put(ctx context.Context, id, document string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(document) == 0 || len(document) > maxDocumentBytes || domain.DocumentIDFor(document) != id {
		return errors.New("invalid document bytes or ID")
	}
	// 相同 ID 对应相同正文，重复提交可直接重写，不设置 TTL。
	return s.client.SetCtx(ctx, documentPrefix+id, document)
}

func (s *Kvrocks) Get(ctx context.Context, id string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !domain.ValidDocumentID(id) {
		return "", errors.New("invalid document ID")
	}
	key := documentPrefix + id
	document, err := s.client.GetCtx(ctx, key)
	if err != nil {
		return "", err
	}
	// go-zero 将不存在的键返回为空字符串。只有缺失时才从旧目录补写并读回核对。
	if document == "" && s.legacy != nil {
		document, err = s.legacy.Get(ctx, id)
		if err != nil {
			return "", err
		}
		if err := s.Put(ctx, id, document); err != nil {
			return "", err
		}
		document, err = s.client.GetCtx(ctx, key)
		if err != nil {
			return "", err
		}
	}
	if document == "" {
		return "", os.ErrNotExist
	}
	if len(document) > maxDocumentBytes || domain.DocumentIDFor(document) != id {
		return "", errors.New("stored document does not match its ID")
	}
	return document, nil
}
