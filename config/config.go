package config

import (
	"os"
	"strconv"
)

type Config struct {
	Server   ServerConfig
	InfluxDB InfluxDBConfig
	Redis    RedisConfig
	Storage  StorageConfig
}

type ServerConfig struct {
	Port int
	Host string
}

type InfluxDBConfig struct {
	URL    string
	Token  string
	Org    string
	Bucket string
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
	Enabled  bool
}

type StorageConfig struct {
	UseMemory bool
}

func Load() *Config {
	port, _ := strconv.Atoi(getEnv("SERVER_PORT", "8080"))
	redisDB, _ := strconv.Atoi(getEnv("REDIS_DB", "0"))

	return &Config{
		Server: ServerConfig{
			Port: port,
			Host: getEnv("SERVER_HOST", "0.0.0.0"),
		},
		InfluxDB: InfluxDBConfig{
			URL:    getEnv("INFLUXDB_URL", "http://localhost:8086"),
			Token:  getEnv("INFLUXDB_TOKEN", ""),
			Org:    getEnv("INFLUXDB_ORG", "analytics"),
			Bucket: getEnv("INFLUXDB_BUCKET", "analytics_tasks"),
		},
		Redis: RedisConfig{
			Addr:     getEnv("REDIS_ADDR", "localhost:6379"),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       redisDB,
			Enabled:  getEnvBool("REDIS_ENABLED", false),
		},
		Storage: StorageConfig{
			UseMemory: getEnvBool("STORAGE_USE_MEMORY", false),
		},
	}
}

func getEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func getEnvBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
