package cfg

import (
	"fmt"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type WorkerConfig struct {
	AppEnv   string `env:"APP_ENV" envDefault:"development"`
	RedisCfg RedisConfig
	SMTPCfg  SMTPConfig
	LogCfg   LogConfig
}

func ReadWorkerConfig() (*WorkerConfig, error) {
	if err := godotenv.Load(); err != nil {
		return nil, fmt.Errorf("error in loading environment variables for .env file: %w", err)
	}

	cfg := &WorkerConfig{}
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
