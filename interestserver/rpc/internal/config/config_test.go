package config

import (
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestKafkaProducerConfig(t *testing.T) {
	var c Config
	if err := conf.Load("../../etc/interest.yaml", &c); err != nil {
		t.Fatal(err)
	}
	p := c.KafkaCfg
	if len(p.Brokers) == 0 || p.Brokers[0] == "" || p.Topic != "content_count_event" || p.ClientID == "" {
		t.Fatal("missing Kafka producer settings or unexpected count topic")
	}
	if !p.Idempotent || p.RequiredAcks != -1 || p.MaxOpenRequests != 1 || p.RetryMax < 1 {
		t.Fatal("inconsistent idempotent producer settings")
	}
	if p.RetryBackoff != 100*time.Millisecond || p.Timeout != 10*time.Second {
		t.Fatalf("unexpected retry backoff %v or timeout %v", p.RetryBackoff, p.Timeout)
	}
}
