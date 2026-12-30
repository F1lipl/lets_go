package svc

import (
	"testing"

	"interestserver/relay/internal/config"

	"github.com/IBM/sarama"
	"github.com/ThreeDotsLabs/watermill/message"
)

func TestWatermillPublisherWithMockBroker(t *testing.T) {
	c, err := config.Load("../../etc/relay.yaml")
	if err != nil {
		t.Fatal(err)
	}
	broker := sarama.NewMockBroker(t, 1)
	defer broker.Close()
	topic := c.KafkaCfg.Topic
	broker.SetHandlerByMap(map[string]sarama.MockResponse{
		"ApiVersionsRequest":    sarama.NewMockApiVersionsResponse(t),
		"MetadataRequest":       sarama.NewMockMetadataResponse(t).SetBroker(broker.Addr(), 1).SetLeader(topic, 0, 1),
		"InitProducerIDRequest": sarama.NewMockInitProducerIDResponse(t).SetProducerID(12),
		"ProduceRequest":        sarama.NewMockProduceResponse(t),
	})
	c.KafkaCfg.Brokers = []string{broker.Addr()}
	p, err := NewKafkaPublisher(c.KafkaCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	msg := message.NewMessage("one", []byte(`{"event_id":"one","content_id":"post"}`))
	if err := p.Publish(topic, msg); err == nil {
		t.Fatal("missing content_id accepted")
	}
	msg.Metadata.Set("content_id", "post")
	if err := p.Publish(topic, msg); err != nil {
		t.Fatal(err)
	}
	for _, exchange := range broker.History() {
		if r, ok := exchange.Request.(*sarama.ProduceRequest); ok && r.RequiredAcks == sarama.WaitForAll {
			return
		}
	}
	t.Fatal("no produce request with all acknowledgements")
}
