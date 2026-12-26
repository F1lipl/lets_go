package svc

import (
	"errors"
	"interestserver/rpc/internal/config"
	"interestserver/rpc/internal/model"

	"github.com/IBM/sarama"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-kafka/v3/pkg/kafka"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/core/syncx"
)

type ServiceContext struct {
	Config              config.Config
	Redis               *redis.Redis
	Sqlconn             sqlx.SqlConn
	InteractionModel    model.UserContentInteractionModel
	SingleFlight        syncx.SingleFlight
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

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DataSource)
	countPublisher, err := NewKafkaPublisher(c.KafkaCfg)
	if err != nil {
		logx.Must(err)
	}
	return &ServiceContext{
		Config:              c,
		Redis:               redis.MustNewRedis(c.InterestRedis),
		Sqlconn:             conn,
		InteractionModel:    model.NewUserContentInteractionModel(conn),
		SingleFlight:        syncx.NewSingleFlight(),
		KafkaCountPublisher: countPublisher,
	}
}
