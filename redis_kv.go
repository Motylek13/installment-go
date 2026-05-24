package main

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type redisSharedKV struct {
	client *redis.Client
	rate   *rateLimiter
}

func newRedisSharedKV(url string) (*redisSharedKV, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opt)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &redisSharedKV{client: client, rate: newRateLimiter()}, nil
}

func (r *redisSharedKV) allow(key string, limit int, window time.Duration) bool {
	ctx := context.Background()
	redisKey := "rl:" + key
	pipe := r.client.Pipeline()
	incr := pipe.Incr(ctx, redisKey)
	pipe.Expire(ctx, redisKey, window)
	if _, err := pipe.Exec(ctx); err != nil {
		return r.rate.allow(key, limit, window)
	}
	count, err := incr.Result()
	if err != nil {
		return r.rate.allow(key, limit, window)
	}
	return int(count) <= limit
}

func (r *redisSharedKV) oauthSet(state string, entry oauthState, ttl time.Duration) error {
	raw, err := marshalOAuthState(entry)
	if err != nil {
		return err
	}
	return r.client.Set(context.Background(), "oauth:"+state, raw, ttl).Err()
}

func (r *redisSharedKV) oauthGet(state string) (oauthState, bool) {
	raw, err := r.client.Get(context.Background(), "oauth:"+state).Bytes()
	if err != nil {
		return oauthState{}, false
	}
	entry, err := unmarshalOAuthState(raw)
	if err != nil || time.Now().After(entry.ExpiresAt) {
		return oauthState{}, false
	}
	return entry, true
}

func (r *redisSharedKV) oauthDelete(state string) {
	_ = r.client.Del(context.Background(), "oauth:"+state).Err()
}

func (r *redisSharedKV) String() string {
	return fmt.Sprintf("redis://%s", r.client.Options().Addr)
}
