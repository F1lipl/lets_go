package svc

import (
	"interestserver/rpc/internal/config"
	"interestserver/rpc/internal/model"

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

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DataSource)
	//countPublisher, err := NewKafkaPublisher(c.KafkaCfg)
	if err != nil {
		logx.Must(err)
	}
	return &ServiceContext{
		Config:           c,
		Redis:            redis.MustNewRedis(c.InterestRedis),
		Sqlconn:          conn,
		InteractionModel: model.NewUserContentInteractionModel(conn),
		SingleFlight:     syncx.NewSingleFlight(),
	}
}
