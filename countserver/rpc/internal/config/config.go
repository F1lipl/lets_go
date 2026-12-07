package config

import (
	"os"
	"strings"
	"unicode"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type LikeCountConfig struct {
	Broker []string
	Topic  string
}
type Config struct {
	zrpc.RpcServerConf
	StorageRedis    *redis.RedisConf
	KafkaLikeConfig *LikeCountConfig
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
		c.KafkaLikeConfig.Broker = brokers
	}
	if topic := os.Getenv("KAFKA_LIKE_TOPIC"); topic != "" {
		c.KafkaLikeConfig.Topic = topic
	}
}
