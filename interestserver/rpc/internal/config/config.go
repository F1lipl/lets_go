package config

import (
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type KafkaProducerConfig struct {
	Brokers         []string
	Topic           string
	ClientID        string
	Idempotent      bool
	RequiredAcks    int16
	MaxOpenRequests int
	RetryMax        int
	RetryBackoff    time.Duration
	Timeout         time.Duration
}

type Config struct {
	zrpc.RpcServerConf
	InterestRedis redis.RedisConf
	DataSource    string
	KafkaCfg      KafkaProducerConfig `json:"KafkaProducer"`
}
