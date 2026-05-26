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
