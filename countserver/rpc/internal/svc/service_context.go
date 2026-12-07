package svc

import (
	"countserver/rpc/internal/config"

	"github.com/zeromicro/go-queue/kq"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config       config.Config
	Redis        *redis.Redis
	LikeProducer *kq.Pusher
}

func NewServiceContext(c config.Config) *ServiceContext {
	svc := &ServiceContext{Config: c}
	svc.Redis = redis.MustNewRedis(*c.StorageRedis)
	svc.LikeProducer = kq.NewPusher(c.KafkaLikeConfig.Broker, c.KafkaLikeConfig.Topic, kq.WithSyncPush())
	return svc
}
