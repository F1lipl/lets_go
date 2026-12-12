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
	brokers, topic, group := slices.Clone(c.KafkaConsumer.Brokers), c.KafkaConsumer.Topic, c.KafkaConsumer.Group
	c.ApplyEnvironment()
	if c.StorageRedis.Host != host || c.StorageRedis.Type != redisType ||
		!slices.Equal(c.KafkaConsumer.Brokers, brokers) || c.KafkaConsumer.Topic != topic || c.KafkaConsumer.Group != group {
		t.Fatal("empty environment changed YAML settings")
	}

	t.Setenv("REDIS_HOST", "redis:6380")
	t.Setenv("REDIS_TYPE", "cluster")
	t.Setenv("KAFKA_BROKERS", "kafka-a:9092, kafka-b:9092")
	t.Setenv("KAFKA_TOPIC", "counts-test")
	t.Setenv("KAFKA_GROUP", "counts-test-group")
	c.ApplyEnvironment()
	reader := c.KafkaConsumer.ReaderConfig()
	if err := reader.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.StorageRedis.Host != "redis:6380" || c.StorageRedis.Type != "cluster" ||
		!slices.Equal(reader.Brokers, []string{"kafka-a:9092", "kafka-b:9092"}) ||
		reader.Topic != "counts-test" || reader.GroupID != "counts-test-group" {
		t.Fatal("environment overrides were not applied")
	}
}
