package consumer

import (
	"context"
	"countserver/rpc/internal/config"
	"countserver/rpc/internal/svc"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
)

type eventStore interface {
	EvalCtx(context.Context, string, []string, ...any) (any, error)
	HsetnxCtx(context.Context, string, string, string) (bool, error)
}

// Message carries the payload and its source position for failed-event storage.

type CountHandler struct {
	config config.KafkaConsumerConfig
	store  eventStore
}

func NewCountHandler(s *svc.ServiceContext) *CountHandler {
	return &CountHandler{config: s.Config.KafkaConsumer, store: s.Redis}
}

func (h *CountHandler) Consumer(msg *message.Message) error {
	if msg.Metadata == nil {
		return nil
	}
	if msg.Context().Err() != nil {
		return msg.Context().Err()
	}
	var event CountEvent
	err := json.Unmarshal(msg.Payload, &event)
	if err != nil {
		return err
	}
	if strings.TrimSpace(event.EventID) == "" || strings.TrimSpace(event.ContentID) == "" || event.Delta == 0 {
		return errors.New("invalid event")
	}
	switch event.CountType {
	case "likes_count", "comment_count", "favorite_count", "share_count":
	default:
		return errors.New("invalid event type")
	}
	err = h.handleMessage(event, msg.Context())
	if err != nil {
		return err
	}
	return nil
}

func (h *CountHandler) handleMessage(event CountEvent, ctx context.Context) error {
	uniqueKeys := []string{event.ContentID, "count:seen:{" + event.ContentID + "}:" + event.EventID}
	updateKeys := event.ContentID

	ttl := int64(h.config.DedupTTL / time.Second)
	var result any
	err := retryStore(ctx, "update", func() error {
		var err error
		result, err = h.store.EvalCtx(ctx, updateCount, uniqueKeys, updateKeys, event.CountType, event.Delta, ttl)
		return err
	})
	if err != nil {
		return err
	}
	switch result {
	case "updated", "duplicate":
		return nil
	case "invalid counter", "counter overflow", "negative counter":
		//return h.saveFailed(ctx, msg, fmt.Errorf("%s: %v", event.CountType, result))
	default:
		return fmt.Errorf("unexpected count result: %v", result)
	}
	return nil

}

// KEYS: content hash, event marker. ARGV: content ID, field, signed delta, TTL in seconds.
const updateCount = `
local countKey, seenKey = KEYS[1], KEYS[2]
local contentID, field, delta, ttl = ARGV[1], ARGV[2], ARGV[3], ARGV[4]
if contentID ~= countKey then return redis.error_reply('ERR content ID mismatch') end
if redis.call('EXISTS', seenKey) == 1 then return 'duplicate' end
if not ttl or not string.match(ttl, '^[1-9]%d*$') then
    return redis.error_reply('ERR invalid dedup TTL')
end

local old = redis.pcall('HGET', countKey, field)
if type(old) == 'table' and old.err then
    if string.find(old.err, 'WRONGTYPE') then return 'invalid counter' end
    return old
end
old = old or '0'
if old ~= '0' and not string.match(old, '^[1-9]%d*$') then return 'invalid counter' end
local function greater(a, b)
    return #a > #b or (#a == #b and a > b)
end
local maxInt64 = '9223372036854775807'
if greater(old, maxInt64) then return 'counter overflow' end
if string.sub(delta, 1, 1) == '-' then
    if greater(string.sub(delta, 2), old) then return 'negative counter' end
elseif #old == 19 or #delta == 19 then
    -- Split off nine decimal digits so Lua can add both parts exactly.
    local function split(n)
        return tonumber(string.sub(n, 1, -10)) or 0, tonumber(string.sub(n, -9))
    end
    local hi, lo = split(old)
    local addHi, addLo = split(delta)
    local maxHi, maxLo = split(maxInt64)
    local sumLo = lo + addLo
    local sumHi = hi + addHi + math.floor(sumLo / 1000000000)
    if sumHi > maxHi or (sumHi == maxHi and sumLo % 1000000000 > maxLo) then
        return 'counter overflow'
    end
end

redis.call('SET', seenKey, '1', 'EX', ttl)
local result = redis.pcall('HINCRBY', countKey, field, delta)
if type(result) == 'table' and result.err then
    redis.call('DEL', seenKey)
    return result
end
return 'updated'
`
