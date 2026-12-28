package redis

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	rclient "github.com/redis/go-redis/v9"
	"go-micro.dev/v6/cache"
)

var (
	ctx              = context.TODO()
	key  string      = "redistestkey"
	val  interface{} = "hello go-micro"
	addr             = cache.WithAddress("redis://127.0.0.1:6379")
)

// TestMemCache tests the in-memory cache implementation.
func TestCache(t *testing.T) {
	if len(os.Getenv("LOCAL")) == 0 {
		t.Skip()
	}

	t.Run("CacheGetMiss", func(t *testing.T) {
		if _, _, err := NewRedisCache(addr).Get(ctx, key); err == nil {
			t.Error("expected to get no value from cache")
		}
	})

	t.Run("CacheGetHit", func(t *testing.T) {
		c := NewRedisCache(addr)

		if err := c.Put(ctx, key, val, 0); err != nil {
			t.Error(err)
		}

		if a, _, err := c.Get(ctx, key); err != nil {
			t.Errorf("Expected a value, got err: %s", err)
		} else if string(a.([]byte)) != val {
			t.Errorf("Expected '%v', got '%v'", val, a)
		}
	})

	t.Run("CacheGetExpired", func(t *testing.T) {
		c := NewRedisCache(addr)
		d := 20 * time.Millisecond

		if err := c.Put(ctx, key, val, d); err != nil {
			t.Error(err)
		}

		<-time.After(25 * time.Millisecond)
		if _, _, err := c.Get(ctx, key); err == nil {
			t.Error("expected to get no value from cache")
		}
	})

	t.Run("CacheGetValid", func(t *testing.T) {
		c := NewRedisCache(addr)
		e := 25 * time.Millisecond

		if err := c.Put(ctx, key, val, e); err != nil {
			t.Error(err)
		}

		<-time.After(20 * time.Millisecond)
		if _, _, err := c.Get(ctx, key); err != nil {
			t.Errorf("expected a value, got err: %s", err)
		}
	})

	t.Run("CacheDeleteHit", func(t *testing.T) {
		c := NewRedisCache(addr)

		if err := c.Put(ctx, key, val, 0); err != nil {
			t.Error(err)
		}

		if err := c.Delete(ctx, key); err != nil {
			t.Errorf("Expected to delete an item, got err: %s", err)
		}

		if _, _, err := c.Get(ctx, key); err == nil {
			t.Errorf("Expected error")
		}
	})
}

// setRecorder keeps the arguments of the last command and never contacts a server.
type setRecorder struct {
	args []interface{}
}

func (r *setRecorder) DialHook(next rclient.DialHook) rclient.DialHook { return next }

func (r *setRecorder) ProcessHook(rclient.ProcessHook) rclient.ProcessHook {
	return func(_ context.Context, cmd rclient.Cmder) error {
		r.args = cmd.Args()
		return nil
	}
}

func (r *setRecorder) ProcessPipelineHook(next rclient.ProcessPipelineHook) rclient.ProcessPipelineHook {
	return next
}

func TestPutExpiration(t *testing.T) {
	tests := []struct {
		name string
		opts []cache.Option
		dur  time.Duration
		want []interface{}
	}{
		{
			name: "default expiration option",
			opts: []cache.Option{cache.Expiration(time.Minute)},
			dur:  cache.DefaultExpiration,
			want: []interface{}{"set", key, val, "ex", int64(60)},
		},
		{
			name: "explicit duration wins over the option",
			opts: []cache.Option{cache.Expiration(time.Minute)},
			dur:  time.Hour,
			want: []interface{}{"set", key, val, "ex", int64(3600)},
		},
		{
			name: "no expiration without the option",
			dur:  cache.DefaultExpiration,
			want: []interface{}{"set", key, val},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewRedisCache(append(tt.opts, addr)...).(*redisCache)
			rec := &setRecorder{}
			c.client.AddHook(rec)

			if err := c.Put(ctx, key, val, tt.dur); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(rec.args, tt.want) {
				t.Errorf("expected command %v, got %v", tt.want, rec.args)
			}
		})
	}
}
