package config

import (
	"slices"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestEnvironmentOverrides(t *testing.T) {
	for _, name := range []string{"REDIS_HOST", "REDIS_TYPE", "KAFKA_BROKERS", "KAFKA_TOPIC", "KAFKA_GROUP"} {
		t.Setenv(name, "")
	}
	var c Config
	if err := conf.Load("../../etc/count.yaml", &c); err != nil {
		t.Fatal(err)
	}
	host, redisType := c.StorageRedis.Host, c.StorageRedis.Type
	brokers, topic, group := slices.Clone(c.KafkaCfg.Brokers), c.KafkaCfg.Topic, c.KafkaCfg.Group
	c.ApplyEnvironment()
	if c.StorageRedis.Host != host || c.StorageRedis.Type != redisType ||
		!slices.Equal(c.KafkaCfg.Brokers, brokers) || c.KafkaCfg.Topic != topic || c.KafkaCfg.Group != group {
		t.Fatal("empty environment changed YAML settings")
	}

	t.Setenv("REDIS_HOST", "redis:6380")
	t.Setenv("REDIS_TYPE", "cluster")
	t.Setenv("KAFKA_BROKERS", "kafka-a:9092, kafka-b:9092")
	t.Setenv("KAFKA_TOPIC", "counts-test")
	t.Setenv("KAFKA_GROUP", "counts-test-group")
	c.ApplyEnvironment()
	consumer := c.KafkaCfg
	if c.StorageRedis.Host != "redis:6380" || c.StorageRedis.Type != "cluster" ||
		!slices.Equal(consumer.Brokers, []string{"kafka-a:9092", "kafka-b:9092"}) ||
		consumer.Topic != "counts-test" || consumer.Group != "counts-test-group" {
		t.Fatal("environment overrides were not applied")
	}
}
