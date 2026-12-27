package config

import "time"

type CanalConfig struct {
	Addr              string
	DataBase          string
	User              string
	ServerID          uint32
	PasswordFile      string
	IncludeTableRegex []string
	HeartbeatPeriod   time.Duration
	ReadTimeout       time.Duration
}

type KafkaProducerConfig struct {
	Brokers         []string
	Topic           string
	ClientID        string
	Idempotent      bool
	RequiredAcks    int16
	MaxOpenRequests int
	RetryMax        int
	RetryBackoff    time.Duration
	Timeout         time.Duration
}

type Config struct {
	Canal    CanalConfig         `json:"MySQL"`
	KafkaCfg KafkaProducerConfig `json:"KafkaProducer"`
}
