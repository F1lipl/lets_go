package consumer

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
)

var (
	consumedEvents = metric.NewCounterVec(&metric.CounterVecOpts{
		Name:   "countserver_kafka_consumed_total",
		Help:   "Successfully applied count events.",
		Labels: []string{"count_type"},
	})

	duplicateEvents = metric.NewCounterVec(&metric.CounterVecOpts{
		Name:   "countserver_kafka_duplicate_total",
		Help:   "Duplicate count events.",
		Labels: []string{"count_type"},
	})

	retries = metric.NewCounterVec(&metric.CounterVecOpts{
		Name:   "countserver_kafka_retries_total",
		Help:   "Redis update retries.",
		Labels: []string{"stage"},
	})

	failedEvents = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_failed_events_total",
		Help: "Events successfully published to DLQ.",
	})

	eventErrors = metric.NewCounterVec(&metric.CounterVecOpts{
		Name:   "countserver_kafka_event_errors_total",
		Help:   "Count event processing errors.",
		Labels: []string{"reason"},
	})

	dlqErrors = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_dlq_errors_total",
		Help: "Failed DLQ publish attempts.",
	})
)

func recordUpdateRetry(err error, delay time.Duration) {
	retries.Inc("update")

	logx.Errorf(
		"Redis update failed, retrying in %s: %v",
		delay,
		err,
	)
}
