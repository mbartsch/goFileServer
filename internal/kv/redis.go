package kv

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const redisPrefix = "ncclone:"

type redisStore struct{ c *redis.Client }

// NewRedis connects to Redis (redis:// or rediss:// URL) and pings it. The URL is never included in errors.
func NewRedis(url string) (*Store, error) {
	o, err := redis.ParseURL(url)
	if err != nil {
		return nil, errors.New("kv: invalid redis url")
	}
	c := redis.NewClient(o)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Ping(ctx).Err(); err != nil {
		c.Close()
		return nil, fmt.Errorf("kv: redis unreachable at %s: %w", o.Addr, err)
	}
	return &Store{&redisStore{c}}, nil
}

func (r *redisStore) set(ctx context.Context, k, v string, ttl time.Duration) error {
	return r.c.Set(ctx, redisPrefix+k, v, ttl).Err()
}

func (r *redisStore) get(ctx context.Context, k string) (string, error) {
	return nf(r.c.Get(ctx, redisPrefix+k).Result())
}

func (r *redisStore) delete(ctx context.Context, k string) error {
	return r.c.Del(ctx, redisPrefix+k).Err()
}

func (r *redisStore) take(ctx context.Context, k string) (string, error) {
	return nf(r.c.GetDel(ctx, redisPrefix+k).Result())
}

func nf(v string, err error) (string, error) {
	if err == redis.Nil {
		return "", ErrNotFound
	}
	return v, err
}

// TTL is set only when INCR creates the key.
var incrScript = redis.NewScript(`local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return n`)

func (r *redisStore) incr(ctx context.Context, k string, ttl time.Duration) (int, error) {
	return incrScript.Run(ctx, r.c, []string{redisPrefix + k}, ttl.Milliseconds()).Int()
}

func (r *redisStore) sweep(context.Context) error { return nil } // Redis expires keys itself
