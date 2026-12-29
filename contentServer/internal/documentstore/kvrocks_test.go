package documentstore

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"contentserver/internal/config"
	"contentserver/internal/domain"

	"github.com/google/uuid"
	"github.com/zeromicro/go-zero/core/conf"
)

func TestKvrocksDocuments(t *testing.T) {
	if os.Getenv("CONTENT_KVROCKS_TEST") != "1" {
		t.Skip("set CONTENT_KVROCKS_TEST=1 for local Kvrocks")
	}
	var c config.Config
	if err := conf.Load("../../etc/content-api.yaml", &c, conf.UseEnv()); err != nil {
		t.Fatal(err)
	}
	if c.Kvrocks == nil || c.Kvrocks.Host != "127.0.0.1:6666" || c.Kvrocks.NonBlock {
		t.Fatal("expected local Kvrocks configuration")
	}
	root := t.TempDir()
	old, err := NewDirectory(root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(c.Kvrocks, root)
	if err != nil {
		t.Fatal(err)
	}
	client := store.(*Kvrocks).client
	ctx := t.Context()
	for _, legacy := range []bool{false, true} {
		body := fmt.Sprintf(`{"schemaVersion":1,"blocks":[{"blockId":"%s","blockType":"paragraph","text":"正文测试"}]}`, uuid.NewString())
		id := domain.DocumentIDFor(body)
		key := documentPrefix + id
		defer client.DelCtx(ctx, key)
		if _, err := store.Get(ctx, id); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing: %v", err)
		}
		if legacy {
			if err := old.Put(ctx, id, body); err != nil {
				t.Fatal(err)
			}
		} else {
			for range 2 {
				if err := store.Put(ctx, id, body); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := old.Get(ctx, id); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("new document written to legacy directory")
			}
		}
		if got, err := store.Get(ctx, id); err != nil || got != body {
			t.Fatalf("read legacy=%t: %v", legacy, err)
		}
		if got, err := client.GetCtx(ctx, key); err != nil || got != body {
			t.Fatalf("read Kvrocks legacy=%t: %v", legacy, err)
		}
		if ttl, err := client.TtlCtx(ctx, key); err != nil || ttl != -1 {
			t.Fatalf("ttl=%d, err=%v", ttl, err)
		}
		if err := store.Put(ctx, id, "different"); err == nil {
			t.Fatal("mismatched document accepted")
		}
		if err := client.SetCtx(ctx, key, "different"); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Get(ctx, id); err == nil {
			t.Fatal("mismatched document returned")
		}
	}
}

func TestDirectoryCompatibility(t *testing.T) {
	store, err := Open(nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.(*Directory); !ok {
		t.Fatal("expected directory backend")
	}
}
