package consumer

type CountEvent struct {
	EventID   string `json:"event_id"`
	ContentID string `json:"content_id"`
	CountType string `json:"count_type"`
	Delta     int64  `json:"delta"`
}
