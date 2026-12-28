package svc

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"interestserver/relay/internal/config"

	"github.com/IBM/sarama"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-kafka/v3/pkg/kafka"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
	"github.com/zeromicro/go-zero/core/logx"
)

type ServiceContext struct {
	Config              config.Config
	Canal               *canal.Canal
	KafkaCountPublisher message.Publisher
}

func NewKafkaPublisher(
	c config.KafkaProducerConfig,
) (*kafka.Publisher, error) {

	cfg := kafka.DefaultSaramaSyncPublisherConfig()

	cfg.ClientID = c.ClientID
	cfg.Producer.Idempotent = c.Idempotent
	cfg.Producer.RequiredAcks = sarama.RequiredAcks(c.RequiredAcks)
	cfg.Net.MaxOpenRequests = c.MaxOpenRequests
	cfg.Producer.Retry.Max = c.RetryMax
	cfg.Producer.Retry.Backoff = c.RetryBackoff
	cfg.Producer.Timeout = c.Timeout

	return kafka.NewPublisher(
		kafka.PublisherConfig{
			Brokers: c.Brokers,
			Marshaler: kafka.NewWithPartitioningMarshaler(
				func(topic string, msg *message.Message) (string, error) {
					key := msg.Metadata.Get("content_id")
					//保证消息的有序性，通过contentID进行分片
					if key == "" {
						return "", errors.New("missing content_id")
					}
					return key, nil
				},
			),
			OverwriteSaramaConfig: cfg,
		},
		watermill.NewStdLogger(false, false),
	)
}

func NewCanal(c config.CanalConfig) (*canal.Canal, error) {
	cfg, err := canalConfig(c)
	if err != nil {
		return nil, err
	}
	return canal.NewCanal(cfg)
}

func canalConfig(c config.CanalConfig) (*canal.Config, error) {
	if c.ServerID == 0 {
		return nil, errors.New("MySQL.ServerID must be nonzero")
	}
	data, err := os.ReadFile(c.PasswordFile)
	if err != nil {
		return nil, fmt.Errorf("read MySQL.PasswordFile: %w", err)
	}
	cfg := canal.NewDefaultConfig()
	cfg.IncludeTableRegex = c.IncludeTableRegex
	cfg.Password = strings.TrimSpace(string(data))
	if cfg.Password == "" {
		return nil, errors.New("empty MySQL.PasswordFile")
	}
	cfg.ServerID = c.ServerID
	cfg.Addr = c.Addr
	cfg.User = c.User
	cfg.HeartbeatPeriod = c.HeartbeatPeriod
	cfg.ReadTimeout = c.ReadTimeout
	cfg.Dump.ExecutionPath = "" // 仅监听增量变更。
	return cfg, nil
}

func NewServiceContext(c config.Config) *ServiceContext {
	canalServer, err := NewCanal(c.Canal)
	if err != nil {
		logx.Must(err)
		return nil
	}
	kafkaCountPublisher, err := NewKafkaPublisher(c.KafkaCfg)
	if err != nil {
		logx.Must(err)
	}
	return &ServiceContext{
		Config:              c,
		Canal:               canalServer,
		KafkaCountPublisher: kafkaCountPublisher,
	}
}
