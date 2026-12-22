package consumer

import "github.com/zeromicro/go-zero/core/metric"

var (
	retries = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_retries_total", Help: "Redis retries by event processing stage.", Labels: []string{"stage"},
	})
	failedEvents = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_failed_events_total", Help: "Invalid events stored for manual processing.",
	})
)
