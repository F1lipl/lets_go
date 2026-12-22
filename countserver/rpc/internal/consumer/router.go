package consumer

import (
	"errors"

	"countserver/rpc/internal/svc"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
)

func NewRouter(svc *svc.ServiceContext) (*message.Router, error) {
	cfg := svc.Config.KafkaCfg
	if cfg.Topic == cfg.DeadLetterTopic {
		return nil, errors.New("Kafka consumer and dead-letter topics must differ")
	}
	router, err := message.NewRouter(message.RouterConfig{
		CloseTimeout: cfg.CloseTimeout,
	}, watermill.NewStdLogger(false, false))
	if err != nil {
		return nil, err
	}
	poisonQueue, err := middleware.PoisonQueueWithFilter(
		svc.KafkaDeadQueuePusher, cfg.DeadLetterTopic, shouldDeadLetter,
	)
	if err != nil {
		return nil, err
	}
	handler := NewCountHandler(svc)
	router.AddConsumerHandler(
		"count_consumer",
		cfg.Topic,
		svc.KafkaConsumer,
		handler.Consumer,
	).AddMiddleware(poisonQueue)
	return router, nil
}
