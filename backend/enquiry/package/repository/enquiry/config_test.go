package enquiry

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func validConfig() Config {
	return Config{
		Weights:     Weights{Mongo: 90, Redis: 10},
		SaveTimeout: 4 * time.Second,
		Mongo:       MongoConfig{URI: "mongodb+srv://user:secret@cluster.example.net/?retryWrites=true", Database: "star_tarot", Collection: "enquiries"},
		Redis:       RedisConfig{URL: "rediss://default:secret@cache.example.net:6379", Stream: "star-tarot:enquiries"},
	}
}

func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	assert.NoError(t, validConfig().Validate())

	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"weights under 100", func(c *Config) { c.Weights.Redis = 5 }, "got 95"},
		{"weights over 100", func(c *Config) { c.Weights.Mongo = 95 }, "got 105"},
		{"negative weight", func(c *Config) { c.Weights = Weights{Mongo: 110, Redis: -10} }, "weights"},
		{"save timeout too short", func(c *Config) { c.SaveTimeout = time.Millisecond }, "save_timeout"},
		{"missing database", func(c *Config) { c.Mongo.Database = "" }, "mongo.database"},
		{"missing collection", func(c *Config) { c.Mongo.Collection = "" }, "mongo.collection"},
		{"missing stream", func(c *Config) { c.Redis.Stream = "" }, "redis.stream"},
		{"wrong mongo scheme", func(c *Config) { c.Mongo.URI = "postgres://user:secret@db" }, "mongo.uri is not a valid"},
		{"wrong redis scheme", func(c *Config) { c.Redis.URL = "http://user:secret@cache" }, "redis.url is not a valid"},
	}
	for _, tc := range tests {
		config := validConfig()
		tc.mutate(&config)
		err := config.Validate()
		assert.ErrorContains(t, err, tc.want, tc.name)
		if err != nil {
			assert.NotContains(t, err.Error(), "secret", "%s: errors never echo credentials", tc.name)
		}
	}
}
