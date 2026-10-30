package cache

import (
	"context"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/marcoEgger/genki/config"
)

func TestWithDefaults_TakesAddrAndDBFromConfigWhenAddrEmpty(t *testing.T) {
	t.Setenv("CACHE_URL", "redis.example:6380")
	t.Setenv("CACHE_DATABASE", "3")
	config.BindFlagSet(Flags())

	got := withDefaults(redis.Options{MinIdleConns: 5})

	if got.Addr != "redis.example:6380" {
		t.Errorf("Addr = %q, want %q", got.Addr, "redis.example:6380")
	}
	if got.DB != 3 {
		t.Errorf("DB = %d, want 3", got.DB)
	}
	if got.MinIdleConns != 5 {
		t.Errorf("MinIdleConns = %d, want 5", got.MinIdleConns)
	}
	if got.OnConnect == nil {
		t.Error("OnConnect = nil, want default")
	}
}

func TestWithDefaults_KeepsExplicitOptions(t *testing.T) {
	t.Setenv("CACHE_URL", "redis.example:6380")
	t.Setenv("CACHE_DATABASE", "3")
	config.BindFlagSet(Flags())

	called := false
	got := withDefaults(redis.Options{
		Addr:        "other:6379",
		DB:          0,
		ReadTimeout: 300 * time.Millisecond,
		OnConnect: func(ctx context.Context, cn *redis.Conn) error {
			called = true
			return nil
		},
	})

	if got.Addr != "other:6379" {
		t.Errorf("Addr = %q, want %q", got.Addr, "other:6379")
	}
	if got.DB != 0 {
		t.Errorf("DB = %d, want 0", got.DB)
	}
	if got.ReadTimeout != 300*time.Millisecond {
		t.Errorf("ReadTimeout = %s, want 300ms", got.ReadTimeout)
	}
	_ = got.OnConnect(context.Background(), nil)
	if !called {
		t.Error("custom OnConnect was replaced")
	}
}

func TestNewRedisCacheWithOptions_DoesNotMutateCallerOptions(t *testing.T) {
	opts := redis.Options{PoolSize: 7}

	c := NewRedisCacheWithOptions(opts)

	if c == nil {
		t.Fatal("cache = nil")
	}
	if opts.Addr != "" || opts.OnConnect != nil {
		t.Errorf("caller options were mutated: %+v", opts)
	}
}
