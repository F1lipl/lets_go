// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
)

type Config struct {
	rest.RestConf
	DataSource                    string
	PostSupplementLookupTimeoutMs int64
	Redis                         redis.RedisConf
	Kvrocks                       *redis.RedisConf `json:",optional"`
	Auth                          struct {
		AccessSecret string
	}
}
