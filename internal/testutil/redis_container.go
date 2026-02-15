package testutil

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/testcontainers/testcontainers-go/modules/redis"
)

// startRedisContainer starts a shared Redis 8 container for the test package.
// Created once via sync.OnceValues. Returns the host:port address.
var startRedisContainer = sync.OnceValues(func() (string, error) {
	ctx := context.Background()

	ctr, err := redis.Run(ctx, "redis:8")
	if err != nil {
		return "", fmt.Errorf("failed to start redis container: %w", err)
	}

	connStr, err := ctr.ConnectionString(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get redis connection string: %w", err)
	}

	u, err := url.Parse(connStr)
	if err != nil {
		return "", fmt.Errorf("failed to parse redis connection string: %w", err)
	}

	return u.Host, nil
})

// GetTestRedisAddr returns the host:port of the shared Redis testcontainer.
func GetTestRedisAddr(t testing.TB) string {
	t.Helper()
	addr, err := startRedisContainer()
	if err != nil {
		t.Fatalf("redis container: %v", err)
	}
	return addr
}

// SetupTestPublisher creates a real event.Publisher connected to the Redis testcontainer.
func SetupTestPublisher(t *testing.T) *event.Publisher {
	t.Helper()
	addr := GetTestRedisAddr(t)
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: addr})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("failed to close publisher: %v", err)
		}
	})
	return event.NewPublisher(client)
}
