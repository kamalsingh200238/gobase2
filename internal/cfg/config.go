// Package cfg reads environment variables
package cfg

type AppServerConfig struct {
	Host         string `env:"SERVER_HOST"          envDefault:"127.0.0.1"`
	Port         int    `env:"SERVER_PORT"          envDefault:"3000"`
	ReadTimeout  int    `env:"SERVER_READ_TIMEOUT"  envDefault:"30"`
	WriteTimeout int    `env:"SERVER_WRITE_TIMEOUT" envDefault:"30"`
}

type DatabaseConfig struct {
	DBURL  string `env:"DATABASE_URL,required"`
	DBName string `env:"DATABASE_NAME,required"`
}

type AuthConfig struct {
	SessionCookieName  string `env:"SESSION_COOKIE_NAME,required"`
	SessionDuration    int    `env:"SESSION_COOKIE_DURATION,required"`
	RememberCookieName string `env:"REMEMBER_COOKIE_NAME,required"`
	RememberDuration   int    `env:"REMEMBER_COOKIE_DURATION,required"`
}

type RedisConfig struct {
	Host string `env:"REDIS_HOST,required"`
	Port int    `env:"REDIS_PORT,required"`
}

type SMTPConfig struct {
	Host        string `env:"MAIL_HOST,required"`
	Port        string `env:"MAIL_PORT,required"`
	Username    string `env:"MAIL_USERNAME,required"`
	Password    string `env:"MAIL_PASSWORD,required"`
	FromAddress string `env:"MAIL_FROM_ADDRESS,required"`
	UseTLS      bool   `env:"MAIL_USE_TLS"`
}

type LogConfig struct {
	Level  string `env:"LOG_LEVEL"  envDefault:"info"`
	Format string `env:"LOG_FORMAT" envDefault:"console"`
}
