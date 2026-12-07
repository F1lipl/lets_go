package config

import (
	"slices"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestEnvironmentOverrides(t *testing.T) {
	for _, name := range []string{"REDIS_HOST", "REDIS_TYPE", "KAFKA_BROKERS", "KAFKA_LIKE_TOPIC"} {
		t.Setenv(name, "")
	}
	var c Config
	if err := conf.Load("../../etc/count.yaml", &c); err != nil {
		t.Fatal(err)
	}
	host, redisType := c.StorageRedis.Host, c.StorageRedis.Type
	brokers, topic := slices.Clone(c.KafkaLikeConfig.Broker), c.KafkaLikeConfig.Topic
	c.ApplyEnvironment()
	if c.StorageRedis.Host != host || c.StorageRedis.Type != redisType ||
		!slices.Equal(c.KafkaLikeConfig.Broker, brokers) || c.KafkaLikeConfig.Topic != topic {
		t.Fatal("empty environment changed YAML settings")
	}

	t.Setenv("REDIS_HOST", "redis:6380")
	t.Setenv("REDIS_TYPE", "cluster")
	t.Setenv("KAFKA_BROKERS", "kafka-a:9092, kafka-b:9092")
	t.Setenv("KAFKA_LIKE_TOPIC", "likes-test")
	c.ApplyEnvironment()
	if c.StorageRedis.Host != "redis:6380" || c.StorageRedis.Type != "cluster" ||
		!slices.Equal(c.KafkaLikeConfig.Broker, []string{"kafka-a:9092", "kafka-b:9092"}) ||
		c.KafkaLikeConfig.Topic != "likes-test" {
		t.Fatal("environment overrides were not applied")
	}
}
