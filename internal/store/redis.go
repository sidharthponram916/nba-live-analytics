package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/redis/go-redis/v9"

	"github.com/sidpo/nba-live/internal/analytics"
)

const (
	DefaultRedisAddr = "localhost:6379"
	UpdatesChannel   = "nba:updates"
	gamesSetKey      = "nba:games"
	gameKeyPrefix    = "nba:game:"
)

type Cache struct {
	rdb *redis.Client
}

func OpenRedis(ctx context.Context, addr string) (*Cache, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		rdb.Close()
		return nil, err
	}
	return &Cache{rdb: rdb}, nil
}

func (c *Cache) Close() error { return c.rdb.Close() }

func (c *Cache) Publish(ctx context.Context, games []*analytics.Game) error {
	if len(games) == 0 {
		return nil
	}
	pipe := c.rdb.Pipeline()
	for _, g := range games {
		b, err := json.Marshal(g)
		if err != nil {
			return err
		}
		pipe.Set(ctx, gameKeyPrefix+g.GameID, b, 0)
		pipe.SAdd(ctx, gamesSetKey, g.GameID)
		pipe.Publish(ctx, UpdatesChannel, b)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (c *Cache) Snapshots(ctx context.Context) ([]json.RawMessage, error) {
	ids, err := c.rdb.SMembers(ctx, gamesSetKey).Result()
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = gameKeyPrefix + id
	}
	vals, err := c.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	out := make([]json.RawMessage, 0, len(vals))
	for _, v := range vals {
		if s, ok := v.(string); ok {
			out = append(out, json.RawMessage(s))
		}
	}
	return out, nil
}

func (c *Cache) Snapshot(ctx context.Context, id string) (json.RawMessage, error) {
	s, err := c.rdb.Get(ctx, gameKeyPrefix+id).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return json.RawMessage(s), err
}

func (c *Cache) Subscribe(ctx context.Context) *redis.PubSub {
	return c.rdb.Subscribe(ctx, UpdatesChannel)
}

func (c *Cache) Reset(ctx context.Context) error {
	ids, err := c.rdb.SMembers(ctx, gamesSetKey).Result()
	if err != nil {
		return err
	}
	keys := []string{gamesSetKey}
	for _, id := range ids {
		keys = append(keys, gameKeyPrefix+id)
	}
	return c.rdb.Del(ctx, keys...).Err()
}
