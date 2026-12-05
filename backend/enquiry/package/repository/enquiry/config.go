package enquiry

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
)

type Weights struct {
	Mongo int `json:"mongo" yaml:"mongo" validate:"gte=0,lte=100"`
	Redis int `json:"redis" yaml:"redis" validate:"gte=0,lte=100"`
}

type Config struct {
	Weights     Weights       `json:"weights" yaml:"weights"`
	SaveTimeout time.Duration `json:"save_timeout" yaml:"save_timeout" validate:"gte=100000000,lte=30000000000"`
	Mongo       MongoConfig   `json:"mongo" yaml:"mongo"`
	Redis       RedisConfig   `json:"redis" yaml:"redis"`
}

func (c Config) Validate() error {
	if err := validation.Struct(c); err != nil {
		return fmt.Errorf("enquiries: %w", err)
	}
	if sum := c.Weights.Mongo + c.Weights.Redis; sum != 100 {
		return fmt.Errorf("enquiries: weights must add up to 100, got %d", sum)
	}
	if !strings.HasPrefix(c.Mongo.URI, "mongodb://") && !strings.HasPrefix(c.Mongo.URI, "mongodb+srv://") {
		return errors.New("enquiries: mongo.uri is not a valid mongodb:// or mongodb+srv:// uri")
	}
	if _, err := redis.ParseURL(c.Redis.URL); err != nil {
		return errors.New("enquiries: redis.url is not a valid redis:// or rediss:// url")
	}
	return nil
}
