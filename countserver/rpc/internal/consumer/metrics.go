package consumer

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
)

func recordUpdateRetry(err error, delay time.Duration) {
	retries.Inc("update")
	logx.Errorf("Redis update failed, retrying in %s: %v", delay, err)
}

var (
	retries = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_retries_total", Help: "Redis retries by event processing stage.", Labels: []string{"stage"},
	})
	failedEvents = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_failed_events_total", Help: "Invalid events stored for manual processing.",
	})
)
