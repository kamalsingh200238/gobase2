package cfg

import (
	"fmt"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type AppConfig struct {
	AppName     string `env:"APP_NAME,required"`
	AppEnv      string `env:"APP_ENV"           envDefault:"development"`
	ServerCfg   AppServerConfig
	DatabaseCfg DatabaseConfig
	AuthCfg     AuthConfig
	RedisCfg    RedisConfig
	LogCfg      LogConfig
}

func ReadAppConfig() (*AppConfig, error) {
	if err := godotenv.Load(); err != nil {
		return nil, fmt.Errorf("error in loading environment variables for .env file: %w", err)
	}

	cfg := &AppConfig{}
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}
