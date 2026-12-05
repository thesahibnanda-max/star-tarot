package enquiry

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
)

const (
	RedisStore  = "redis"
	streamField = "enquiry"
)

type RedisConfig struct {
	URL    string `json:"url" yaml:"url" validate:"required"`
	Stream string `json:"stream" yaml:"stream" validate:"required,max=200"`
}

type redisRepo struct {
	client *redis.Client
	stream string
}

func NewRedisClient(url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("enquiry: redis url is invalid")
	}
	opts.DialTimeout = 5 * time.Second
	opts.ReadTimeout = 3 * time.Second
	opts.WriteTimeout = 3 * time.Second
	opts.MaxRetries = 2
	return redis.NewClient(opts), nil
}

func NewRedis(client *redis.Client, stream string) Repository {
	return &redisRepo{client: client, stream: stream}
}

func (r *redisRepo) Name() string {
	return RedisStore
}

func (r *redisRepo) Save(ctx context.Context, enquiry Enquiry) error {
	payload, err := utils.ObjectToStringJSON(enquiry)
	if err != nil {
		return fmt.Errorf("redis encode: %w", err)
	}
	if err := r.client.XAdd(ctx, &redis.XAddArgs{Stream: r.stream, ID: "*", Values: []any{streamField, payload}}).Err(); err != nil {
		return fmt.Errorf("redis xadd: %w", err)
	}
	return nil
}

func (r *redisRepo) Oldest(ctx context.Context, limit int) ([]Record, error) {
	messages, err := r.client.XRangeN(ctx, r.stream, "-", "+", int64(limit)).Result()
	if err != nil {
		return nil, fmt.Errorf("redis xrange: %w", err)
	}
	records := make([]Record, 0, len(messages))
	for _, message := range messages {
		records = append(records, Record{Ref: message.ID, Store: RedisStore, Enquiry: decodeMessage(message)})
	}
	return records, nil
}

func decodeMessage(message redis.XMessage) Enquiry {
	payload, ok := message.Values[streamField].(string)
	if !ok {
		return unreadable(message.ID, fmt.Sprint(message.Values))
	}
	enquiry, err := utils.StringToObjectJSON[Enquiry](payload)
	if err != nil || enquiry.ID == "" {
		return unreadable(message.ID, payload)
	}
	return enquiry
}

func (r *redisRepo) Delete(ctx context.Context, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	if err := r.client.XDel(ctx, r.stream, refs...).Err(); err != nil {
		return fmt.Errorf("redis xdel: %w", err)
	}
	return nil
}

func (r *redisRepo) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

func (r *redisRepo) Close(context.Context) error {
	return r.client.Close()
}
