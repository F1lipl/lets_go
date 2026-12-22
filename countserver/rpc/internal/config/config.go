package config

import (
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/IBM/sarama"
	"github.com/ThreeDotsLabs/watermill-kafka/v3/pkg/kafka"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type KafkaConsumerConfig struct {
	Brokers         []string
	Topic           string
	DeadLetterTopic string
	Group           string

	MinBytes int32
	MaxBytes int32

	NackResendSleep     time.Duration `json:",default=1s"`
	ReconnectRetrySleep time.Duration `json:",default=3s"`

	CloseTimeout time.Duration `json:",default=10s"`
	DedupTTL     time.Duration `json:",default=30m"`
}

func (c KafkaConsumerConfig) SubscriberConfig() kafka.SubscriberConfig {
	cfg := kafka.DefaultSaramaSubscriberConfig()
	cfg.Consumer.Offsets.Initial = sarama.OffsetOldest
	cfg.Consumer.Fetch.Min = c.MinBytes
	cfg.Consumer.Fetch.MaxBytes = c.MaxBytes
	return kafka.SubscriberConfig{
		Brokers:               c.Brokers,
		ConsumerGroup:         c.Group,
		Unmarshaler:           kafka.DefaultMarshaler{},
		OverwriteSaramaConfig: cfg,
		NackResendSleep:       c.NackResendSleep,
		ReconnectRetrySleep:   c.ReconnectRetrySleep,
	}
}

type Config struct {
	zrpc.RpcServerConf
	StorageRedis *redis.RedisConf
	KafkaCfg     KafkaConsumerConfig `json:"KafkaConsumer"`
}

// ApplyEnvironment overrides the Redis and Kafka settings loaded from YAML.
func (c *Config) ApplyEnvironment() {
	if host := os.Getenv("REDIS_HOST"); host != "" {
		c.StorageRedis.Host = host
	}
	if redisType := os.Getenv("REDIS_TYPE"); redisType != "" {
		c.StorageRedis.Type = redisType
	}
	if brokers := strings.FieldsFunc(os.Getenv("KAFKA_BROKERS"), func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	}); len(brokers) > 0 {
		c.KafkaCfg.Brokers = brokers
	}
	if topic := os.Getenv("KAFKA_TOPIC"); topic != "" {
		c.KafkaCfg.Topic = topic
	}
	if group := os.Getenv("KAFKA_GROUP"); group != "" {
		c.KafkaCfg.Group = group
	}
}
