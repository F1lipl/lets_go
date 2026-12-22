package consumer

import (
	"countserver/rpc/internal/svc"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
)

func NewRouter(svc *svc.ServiceContext) (*message.Router, error) {
	cfg := svc.Config.KafkaConsumer
	router, err := message.NewRouter(message.RouterConfig{
		CloseTimeout: cfg.CloseTimeout,
	}, watermill.NewStdLogger(false, false))
	if err != nil {
		return nil, err
	}
	handler := NewCountHandler(svc)
	router.AddConsumerHandler(
		"count_consumer",
		svc.Config.KafkaConsumer.Topic,
		svc.KafkaConsumer,
		handler.Consumer,
	)
	return router, nil
}
