package config

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
)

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

type DispatchConfig struct {
	Workers       int
	QueueSize     int
	BatchSize     int
	FlushInterval time.Duration
	ScanInterval  time.Duration
}

type Config struct {
	Dispatch DispatchConfig
	Canal    CanalConfig         `json:"MySQL"`
	KafkaCfg KafkaProducerConfig `json:"KafkaProducer"`
}

// Load 以 YAML 所在目录为基准解析相对路径。
func Load(path string) (Config, error) {
	var c Config
	path, err := filepath.Abs(path)
	if err != nil {
		return Config{}, err
	}
	if err := conf.Load(path, &c); err != nil {
		return Config{}, err
	}
	d := c.Dispatch
	if d.Workers <= 0 || d.QueueSize <= 0 || d.BatchSize <= 0 || d.BatchSize > 10000 || d.FlushInterval <= 0 || d.ScanInterval <= 0 {
		return Config{}, errors.New("invalid Dispatch settings: use positive values and BatchSize <= 10000")
	}
	if c.KafkaCfg.RequiredAcks == 0 || c.KafkaCfg.Topic == "" {
		return Config{}, errors.New("outbox requires a Kafka topic and publish acknowledgements")
	}
	if !filepath.IsAbs(c.Canal.PasswordFile) {
		c.Canal.PasswordFile = filepath.Join(filepath.Dir(path), c.Canal.PasswordFile)
	}
	return c, nil
}
