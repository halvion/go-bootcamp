package shared

import (
	"context"
	"encoding/json"
	"os"
	"time"

	gocache "github.com/patrickmn/go-cache"
	"github.com/redis/go-redis/v9"
)

type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration)
	Del(ctx context.Context, keys ...string)
}

func NewCache() Cache {
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		return redisCache{redis.NewClient(&redis.Options{Addr: addr})}
	}
	return memCache{gocache.New(time.Minute, 5*time.Minute)}
}

func GetJSON(ctx context.Context, c Cache, key string, v any) bool {
	b, ok := c.Get(ctx, key)
	return ok && json.Unmarshal(b, v) == nil
}

func SetJSON(ctx context.Context, c Cache, key string, v any, ttl time.Duration) {
	if b, err := json.Marshal(v); err == nil {
		c.Set(ctx, key, b, ttl)
	}
}

type memCache struct{ c *gocache.Cache }

func (m memCache) Get(_ context.Context, key string) ([]byte, bool) {
	v, ok := m.c.Get(key)
	if !ok {
		return nil, false
	}
	return v.([]byte), true
}

func (m memCache) Set(_ context.Context, key string, val []byte, ttl time.Duration) {
	m.c.Set(key, val, ttl)
}

func (m memCache) Del(_ context.Context, keys ...string) {
	for _, k := range keys {
		m.c.Delete(k)
	}
}

type redisCache struct{ r *redis.Client }

func (r redisCache) Get(ctx context.Context, key string) ([]byte, bool) {
	b, err := r.r.Get(ctx, key).Bytes()
	return b, err == nil
}

func (r redisCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) {
	r.r.Set(ctx, key, val, ttl)
}

func (r redisCache) Del(ctx context.Context, keys ...string) {
	r.r.Del(ctx, keys...)
}
