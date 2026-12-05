package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"example.com/sandbox/backend/internal/models"
)

// CacheTTL is how long a creative stays in the read-through cache.
const CacheTTL = 60 * time.Second

// CreativeCache is the read-through cache in front of GET /v1/creatives/{id}.
type CreativeCache interface {
	Get(ctx context.Context, id string) (CachedCreative, bool, error)
	Set(ctx context.Context, c CachedCreative) error
}

// CachedCreative keeps the owning organization beside the creative, so a hit is served only
// to that organization; any other caller falls through to the database, where row-level
// security answers.
type CachedCreative struct {
	OrgID    string          `json:"org_id"`
	Creative models.Creative `json:"creative"`
}

// Cacheable reports whether a creative may be cached. A pending creative changes when the
// worker tags it, out of the backend's sight, so only a settled one is kept for the TTL.
func Cacheable(c models.Creative) bool {
	return c.Status == "tagged" || c.Status == "failed"
}

// RedisCache stores each creative under `creative:<id>`.
type RedisCache struct {
	Client *redis.Client
	TTL    time.Duration
}

func cacheKey(id string) string { return "creative:" + id }

func (r *RedisCache) Get(ctx context.Context, id string) (CachedCreative, bool, error) {
	raw, err := r.Client.Get(ctx, cacheKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return CachedCreative{}, false, nil
	}
	if err != nil {
		return CachedCreative{}, false, err
	}
	var c CachedCreative
	if err := json.Unmarshal(raw, &c); err != nil {
		return CachedCreative{}, false, err
	}
	return c, true, nil
}

func (r *RedisCache) Set(ctx context.Context, c CachedCreative) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return r.Client.Set(ctx, cacheKey(c.Creative.Id), raw, r.TTL).Err()
}
