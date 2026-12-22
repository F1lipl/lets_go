package svc

import (
	"countserver/rpc/internal/config"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-kafka/v3/pkg/kafka"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config        config.Config
	Redis         *redis.Redis
	KafkaConsumer *kafka.Subscriber
}

func NewServiceContext(c config.Config) *ServiceContext {
	consumer, err := kafka.NewSubscriber(
		c.KafkaConsumer.SubscriberConfig(),
		watermill.NewStdLogger(false, false),
	)
	logx.Must(err)

	return &ServiceContext{
		Config:        c,
		Redis:         redis.MustNewRedis(*c.StorageRedis),
		KafkaConsumer: consumer,
	}
}
