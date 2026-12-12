package consumer

import (
	"strconv"

	"github.com/segmentio/kafka-go"
	"github.com/zeromicro/go-zero/core/metric"
)

var (
	retries = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_retries_total", Help: "Kafka retries by stage.", Labels: []string{"stage"},
	})
	restarts = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_reader_restarts_total", Help: "Kafka reader restarts.",
	})
	consumerStops = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_consumer_errors_total", Help: "Terminal consumer errors.",
	})
	failedEvents = metric.NewCounterVec(&metric.CounterVecOpts{
		Name: "countserver_kafka_failed_events_total", Help: "Invalid events stored for manual processing.",
	})
	committedOffset = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Name: "countserver_kafka_committed_offset", Help: "Next offset after the last successful commit.",
		Labels: []string{"topic", "partition"},
	})
)

func recordCommit(msg kafka.Message) {
	committedOffset.Set(float64(msg.Offset+1), msg.Topic, strconv.Itoa(msg.Partition))
}
