package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/logx"
)

type eventStore interface {
	EvalCtx(context.Context, string, []string, ...any) (any, error)
	HsetnxCtx(context.Context, string, string, string) (bool, error)
}

type CountEvent struct {
	EventID   string `json:"event_id"`
	ContentID string `json:"content_id"`
	CountType string `json:"count_type"`
	Delta     int64  `json:"delta"`
}

func (k *KafkaConsumer) HandleMessage(ctx context.Context, msg *kafka.Message) error {
	return k.handleMessage(ctx, ctx, msg)
}

func (k *KafkaConsumer) handleMessage(fetchCtx, workCtx context.Context, msg *kafka.Message) error {
	var event CountEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		return k.saveFailed(fetchCtx, workCtx, msg, err)
	}
	if strings.TrimSpace(event.EventID) == "" || strings.TrimSpace(event.ContentID) == "" || event.Delta == 0 {
		return k.saveFailed(fetchCtx, workCtx, msg, errors.New("missing event_id, content_id or nonzero delta"))
	}
	switch event.CountType {
	case "likes_count", "comment_count", "favorite_count", "share_count":
	default:
		return k.saveFailed(fetchCtx, workCtx, msg, errors.New("unknown count_type"))
	}

	keys := []string{event.ContentID, "count:seen:{" + event.ContentID + "}:" + event.EventID}
	delta := strconv.FormatInt(event.Delta, 10)
	maxBefore := int64(math.MaxInt64)
	if event.Delta > 0 {
		maxBefore -= event.Delta
	}
	ttl := int64(k.config.DedupTTL / time.Second)
	var result any
	err := retry(fetchCtx, "update", retryRedis, func() error {
		var err error
		result, err = k.store.EvalCtx(workCtx, updateCount, keys, event.CountType, delta, ttl, maxBefore)
		return err
	})
	if err != nil {
		return err
	}
	switch result {
	case "updated", "duplicate":
		return nil
	case "invalid counter", "counter overflow", "negative counter":
		return k.saveFailed(fetchCtx, workCtx, msg, fmt.Errorf("%s: %v", event.CountType, result))
	default:
		return fmt.Errorf("unexpected count result: %v", result)
	}
}

// Redis scripts do not roll back on error. Remove the marker if HINCRBY fails.
// Compare decimal strings to avoid rounding large int64 values in Lua.
const updateCount = `
if redis.call('EXISTS', KEYS[2]) == 1 then return 'duplicate' end
local old = redis.pcall('HGET', KEYS[1], ARGV[1])
if type(old) == 'table' and old.err then
    if string.find(old.err, 'WRONGTYPE') then return 'invalid counter' end
    return old
end
old = old or '0'
if old ~= '0' and not string.match(old, '^[1-9]%d*$') then return 'invalid counter' end
local function greater(a, b)
    return #a > #b or (#a == #b and a > b)
end
if greater(old, ARGV[4]) then return 'counter overflow' end
if string.sub(ARGV[2], 1, 1) == '-' then
    if greater(string.sub(ARGV[2], 2), old) then return 'negative counter' end
end
redis.call('SET', KEYS[2], '1', 'EX', ARGV[3])
local result = redis.pcall('HINCRBY', KEYS[1], ARGV[1], ARGV[2])
if type(result) == 'table' and result.err then
    redis.call('DEL', KEYS[2])
    return result
end
return 'updated'
`

// Save the original bytes even when the payload is not valid JSON.
func (k *KafkaConsumer) saveFailed(fetchCtx, workCtx context.Context, msg *kafka.Message, reason error) error {
	group := k.config.Group
	key := fmt.Sprintf("count:failed:%s:%s:%d", group, msg.Topic, msg.Partition)
	field := strconv.FormatInt(msg.Offset, 10)
	record, err := json.Marshal(struct {
		Key    []byte `json:"key"`
		Value  []byte `json:"value"`
		Reason string `json:"reason"`
	}{msg.Key, msg.Value, reason.Error()})
	if err != nil {
		return err
	}
	var saved bool
	err = retry(fetchCtx, "save_failed", retryRedis, func() error {
		var err error
		saved, err = k.store.HsetnxCtx(workCtx, key, field, string(record))
		return err
	})
	if err != nil {
		return fmt.Errorf("save failed event %s at %s: %w", key, field, err)
	}
	if saved {
		failedEvents.Inc()
		logx.Errorf("Kafka event saved in %s at offset %d: %v", key, msg.Offset, reason)
	}
	return nil
}
