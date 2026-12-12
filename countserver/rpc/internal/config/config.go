package config

import (
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type KafkaConsumerConfig struct {
	Brokers  []string
	Topic    string
	Group    string
	MinBytes int
	MaxBytes int
	DedupTTL time.Duration `json:",default=192h"`
}

func (c KafkaConsumerConfig) ReaderConfig() kafka.ReaderConfig {
	return kafka.ReaderConfig{
		Brokers:        c.Brokers,
		Topic:          c.Topic,
		GroupID:        c.Group,
		MinBytes:       c.MinBytes,
		MaxBytes:       c.MaxBytes,
		StartOffset:    kafka.FirstOffset,
		CommitInterval: 0,
	}
}

type Config struct {
	zrpc.RpcServerConf
	StorageRedis  *redis.RedisConf
	KafkaConsumer KafkaConsumerConfig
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
		c.KafkaConsumer.Brokers = brokers
	}
	if topic := os.Getenv("KAFKA_TOPIC"); topic != "" {
		c.KafkaConsumer.Topic = topic
	}
	if group := os.Getenv("KAFKA_GROUP"); group != "" {
		c.KafkaConsumer.Group = group
	}
}
