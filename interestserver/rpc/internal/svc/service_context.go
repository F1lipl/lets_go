package svc

import (
	"interestserver/rpc/internal/config"
	"interestserver/rpc/internal/model"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/core/syncx"
)

type ServiceContext struct {
	Config           config.Config
	Redis            *redis.Redis
	InteractionModel model.UserContentInteractionModel
	SingleFlight     syncx.SingleFlight
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DataSource)
	return &ServiceContext{
		Config:           c,
		Redis:            redis.MustNewRedis(c.InterestRedis),
		InteractionModel: model.NewUserContentInteractionModel(conn),
		SingleFlight:     syncx.NewSingleFlight(),
	}
}
