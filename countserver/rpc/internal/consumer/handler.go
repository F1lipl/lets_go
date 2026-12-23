package consumer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"countserver/rpc/internal/config"
	"countserver/rpc/internal/retry"
	"countserver/rpc/internal/svc"

	"github.com/ThreeDotsLabs/watermill/message"
)

type eventStore interface {
	EvalCtx(context.Context, string, []string, ...any) (any, error)
}

type CountHandler struct {
	config config.KafkaConsumerConfig
	store  eventStore
}

func NewCountHandler(s *svc.ServiceContext) *CountHandler {
	return &CountHandler{config: s.Config.KafkaCfg, store: s.Redis}
}

func (h *CountHandler) Consumer(msg *message.Message) error {
	ctx := msg.Context()
	if err := ctx.Err(); err != nil {
		return err
	}

	event, err := decodeEvent(msg.Payload)
	if err == nil {
		err = h.handleMessage(event, ctx)
	}
	if failure, ok := errors.AsType[*deadLetterError](err); ok {
		if msg.Metadata == nil {
			msg.Metadata = make(message.Metadata)
		}
		msg.Metadata.Set("count_error_code", failure.code)
	}
	return err
}

func decodeEvent(payload []byte) (CountEvent, error) {
	var event CountEvent
	data := bytes.TrimSpace(payload)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return event, ErrEmptyPayload
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		var fieldErr *json.UnmarshalTypeError
		if errors.As(err, &fieldErr) {
			return event, fmt.Errorf("%w: %w", ErrInvalidField, err)
		}
		return event, fmt.Errorf("%w: %w", ErrInvalidJSON, err)
	}
	switch {
	case strings.TrimSpace(event.EventID) == "":
		return event, ErrMissingEventID
	case strings.TrimSpace(event.ContentID) == "":
		return event, ErrMissingContentID
	case strings.TrimSpace(event.CountType) == "":
		return event, ErrMissingCountType
	case event.Delta == 0:
		return event, ErrInvalidDelta
	}
	switch event.CountType {
	case "likes_count", "comment_count", "favorite_count", "share_count":
		return event, nil
	default:
		return event, fmt.Errorf("%w: %.64q", ErrUnknownCountType, event.CountType)
	}
}

func (h *CountHandler) handleMessage(event CountEvent, ctx context.Context) error {
	uniqueKeys := []string{event.ContentID, "count:seen:{" + event.ContentID + "}:" + event.EventID}
	updateKeys := event.ContentID

	ttl := int64(h.config.DedupTTL / time.Second)
	if ttl < 1 {
		return errors.New("KafkaCfg.DedupTTL must be at least one second")
	}
	result, err := retry.Do(ctx, retry.Policy{
		Retryable: retry.IsTransientRedis,
		Notify:    recordUpdateRetry,
	}, func() (any, error) {
		return h.store.EvalCtx(ctx, updateCount, uniqueKeys, updateKeys, event.CountType, event.Delta, ttl)
	})
	if err != nil {
		return fmt.Errorf("update %s in Redis: %w", event.CountType, err)
	}
	switch result {
	case "updated":
		consumedEvents.Inc(event.CountType)
		return nil

	case "duplicate":
		duplicateEvents.Inc(event.CountType)
		return nil

	case "wrong type":
		return ErrCounterWrongType

	case "invalid counter":
		return ErrCounterFormat

	case "counter overflow":
		return ErrCounterOverflow

	case "negative counter":
		return ErrCounterNegative

	default:
		return fmt.Errorf("unexpected count result: %v", result)
	}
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
    if string.find(old.err, 'WRONGTYPE') then return 'wrong type' end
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
