package config

import (
	"path/filepath"
	"testing"
	"time"
)

func TestKafkaProducerConfig(t *testing.T) {
	c, err := Load("../../etc/relay.yaml")
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs("../../../.runtime/relay.mysql")
	if err != nil || c.Canal.PasswordFile != want || c.Canal.ServerID != 1001 {
		t.Fatalf("unexpected Canal configuration: path=%q serverID=%d err=%v", c.Canal.PasswordFile, c.Canal.ServerID, err)
	}
	p := c.KafkaCfg
	d := c.Dispatch
	if c.Canal.DataBase != "interest_server" || d.BatchSize != 100 || d.FlushInterval != 100*time.Millisecond || d.ScanInterval != 10*time.Second {
		t.Fatal("unexpected outbox configuration")
	}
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
