package main

import (
	"sync"

	"github.com/caarlos0/env/v10"
)

var (
	instance *Config
	once     sync.Once
)

type Config struct {
	ServiceName       string `env:"SERVICE_NAME" envDefault:"sustoj-backend"`
	Port              int    `env:"PORT" envDefault:"3737"`
	Environment       string `env:"APP_ENV" envDefault:"development"`
	CollectorAddr     string `env:"OTEL_COLLECTOR_ADDR" envDefault:"localhost:4317"`
	CollectorInsecure bool   `env:"OTEL_COLLECTOR_INSECURE" envDefault:"false"`
	DbDSN             string `env:"DB_DSN" envDefault:"postgres://sustoj:secret@localhost:5432/sustoj?sslmode=disable"`
	S3Endpoint        string `env:"S3_ENDPOINT" envDefault:"http://localhost:9000"`
	S3Region          string `env:"S3_REGION" envDefault:"us-east-1"`
	S3AccessKey       string `env:"S3_ACCESS_KEY" envDefault:"rustfsadmin"`
	S3SecretKey       string `env:"S3_SECRET_KEY" envDefault:"rustfsadmin"`
	S3BucketName      string `env:"S3_BUCKET_NAME" envDefault:"sustoj-verifications"`
	SMTPHost          string `env:"SMTP_HOST" envDefault:"localhost"`
	SMTPPort          int    `env:"SMTP_PORT" envDefault:"1025"`
	SMTPUsername      string `env:"SMTP_USERNAME" envDefault:""`
	SMTPPassword      string `env:"SMTP_PASSWORD" envDefault:""`
	SMTPSender        string `env:"SMTP_SENDER" envDefault:"noreply@sustoj.org"`
	JudgeServerSecret string `env:"JUDGE_SERVER_SECRET" envDefault:"judgesecret"`
}

func GetConfig() *Config {
	return instance
}

func LoadConfig() error {
	var err error
	once.Do(func() {
		cfg := &Config{}
		err = env.Parse(cfg)
		if err == nil {
			instance = cfg
		}
	})

	return err
}
