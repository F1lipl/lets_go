package svc

import (
	"countserver/rpc/internal/config"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ServiceContext struct {
	Config config.Config
	Redis  *redis.Redis
}

func NewServiceContext(c config.Config) *ServiceContext {
	svc := &ServiceContext{Config: c}
	svc.Redis = redis.MustNewRedis(*c.StorageRedis)
	return svc
}
