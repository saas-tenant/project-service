package config

import "os"

type Config struct {
	AppPort                  string
	Env                      string
	DatabaseURL              string
	InternalJWTPublicKeyPath string
	RedisAddr                string
	RedisPassword            string
	RedisDB                  int
	RabbitMQURL              string
	MinIOEndpoint            string
	MinIOAccessKey           string
	MinIOSecretKey           string
	MinIOBucket              string
	MinIOUseSSL              bool
}

func Load() *Config {
	return &Config{
		AppPort:        getEnv("APP_PORT", "4001"),
		Env:            getEnv("APP_ENV", "development"),
		DatabaseURL:    getEnv("DATABASE_URL", ""),
		RedisAddr:      getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:  getEnv("REDIS_PASSWORD", ""),
		MinIOEndpoint:  getEnv("MINIO_ENDPOINT", "127.0.0.1:9000"),
		MinIOAccessKey: getEnv("MINIO_ACCESS_KEY", ""),
		MinIOSecretKey: getEnv("MINIO_SECRET_KEY", ""),
		MinIOBucket:    getEnv("MINIO_BUCKET", "saas-files"),
		MinIOUseSSL:    getEnv("MINIO_USE_SSL", "false") == "true",
		RabbitMQURL: getEnv(
			"RABBITMQ_URL",
			"amqp://guest:guest@127.0.0.1:5672/",
		),
		RedisDB: 0,
		InternalJWTPublicKeyPath: getEnv(
			"INTERNAL_JWT_PUBLIC_KEY_PATH",
			"./keys/jwt-public.pem",
		),
	}
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	return value
}
