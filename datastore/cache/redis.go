package cache

import (
	"context"
	"time"

	"github.com/go-redis/cache/v8"
	"github.com/go-redis/redis/extra/redisotel/v8"
	"github.com/go-redis/redis/v8"
	"github.com/marcoEgger/genki/config"
	"github.com/marcoEgger/genki/logger"
	"github.com/spf13/pflag"
)

const (
	CacheUrl      = "cache-url"
	CacheDatabase = "cache-database"
)

//goland:noinspection GoUnusedExportedFunction
func NewRedisCache(hooks ...redis.Hook) *cache.Cache {
	return NewRedisCacheWithOptions(redis.Options{}, hooks...)
}

// NewRedisCacheWithOptions creates a cache backed by a Redis client built from opts.
// If opts.Addr is empty, Addr and DB are taken from the cache-url and cache-database flags.
// If opts.OnConnect is nil, a debug log is emitted on every new connection.
//
//goland:noinspection GoUnusedExportedFunction
func NewRedisCacheWithOptions(opts redis.Options, hooks ...redis.Hook) *cache.Cache {
	opts = withDefaults(opts)
	redisClient := redis.NewClient(&opts)
	redisClient.AddHook(redisotel.NewTracingHook())
	for _, hook := range hooks {
		redisClient.AddHook(hook)
	}
	return cache.New(&cache.Options{
		Redis:      redisClient,
		LocalCache: cache.NewTinyLFU(5000, time.Minute),
	})
}

func withDefaults(opts redis.Options) redis.Options {
	if opts.Addr == "" {
		opts.Addr = config.GetString(CacheUrl)
		opts.DB = config.GetInt(CacheDatabase)
	}
	if opts.OnConnect == nil {
		opts.OnConnect = func(ctx context.Context, cn *redis.Conn) error {
			logger.Debugf("connected to redis")
			return nil
		}
	}
	return opts
}

//goland:noinspection GoUnusedExportedFunction
func Flags() *pflag.FlagSet {
	fs := pflag.NewFlagSet("redis-cache", pflag.ContinueOnError)
	fs.String(CacheUrl, "cache-1-redis-master.cache.svc.cluster.local:6379", "the cache URL including port")
	fs.Int(CacheDatabase, 0, "the redis cache database number including port")
	return fs
}
