package svc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"interestserver/relay/internal/config"
	"interestserver/relay/internal/model"

	"github.com/IBM/sarama"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-kafka/v3/pkg/kafka"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/go-mysql-org/go-mysql/canal"
	"github.com/go-sql-driver/mysql"
)

type ServiceContext struct {
	Config              config.Config
	Outbox              model.CountOutboxModel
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

func outboxConfig(c config.CanalConfig) (*mysql.Config, error) {
	cfg, err := canalConfig(c)
	if err != nil {
		return nil, err
	}
	m := mysql.NewConfig()
	m.Net, m.Addr, m.User, m.Passwd, m.DBName = "tcp", cfg.Addr, cfg.User, cfg.Password, c.DataBase
	m.Timeout, m.ReadTimeout, m.WriteTimeout = 5*time.Second, 5*time.Second, 5*time.Second
	return m, nil
}

func NewServiceContext(ctx context.Context, c config.Config) (*ServiceContext, error) {
	cfg, err := outboxConfig(c.Canal)
	if err != nil {
		return nil, err
	}
	outbox, err := model.NewCountOutboxModel(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pub, err := NewKafkaPublisher(c.KafkaCfg)
	if err != nil {
		return nil, errors.Join(err, outbox.Close())
	}
	return &ServiceContext{Config: c, Outbox: outbox, KafkaCountPublisher: pub}, nil
}

func (sc *ServiceContext) Close() error {
	return errors.Join(sc.KafkaCountPublisher.Close(), sc.Outbox.Close())
}
