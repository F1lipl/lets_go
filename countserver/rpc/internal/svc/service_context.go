package svc

import (
	"countserver/rpc/internal/config"

	"github.com/IBM/sarama"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-kafka/v3/pkg/kafka"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config               config.Config
	Redis                *redis.Redis
	KafkaConsumer        *kafka.Subscriber
	KafkaDeadQueuePusher *kafka.Publisher
}

func NewServiceContext(c config.Config) *ServiceContext {

	logger := watermill.NewStdLogger(false, false)

	consumer, err := kafka.NewSubscriber(
		c.KafkaCfg.SubscriberConfig(),
		logger,
	)
	logx.Must(err)

	publishCfg := kafka.DefaultSaramaSyncPublisherConfig()
	publishCfg.Producer.RequiredAcks = sarama.WaitForAll

	deadQueuePusher, err := kafka.NewPublisher(
		kafka.PublisherConfig{
			Brokers:               c.KafkaCfg.Brokers,
			Marshaler:             kafka.DefaultMarshaler{},
			OverwriteSaramaConfig: publishCfg,
		},
		logger,
	)
	logx.Must(err)
	return &ServiceContext{
		Config:               c,
		Redis:                redis.MustNewRedis(*c.StorageRedis),
		KafkaConsumer:        consumer,
		KafkaDeadQueuePusher: deadQueuePusher,
	}
}
