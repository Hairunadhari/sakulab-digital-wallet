package main

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"

	"sakulab/internal/delivery"
	"sakulab/internal/transport"
)

func startEvents(ctx context.Context, h *transport.API) func() {
	c := h.S.C
	if c.Redis != "" {
		h.Redis = redis.NewClient(
			&redis.Options{Addr: c.Redis, MaxRetries: -1, DialTimeout: 200 * time.Millisecond},
		)
	}
	worker := delivery.Worker{S: h.S, Hub: h.Hub}
	go worker.Run(ctx)
	return func() {
		if h.Redis != nil {
			_ = h.Redis.Close()
		}
	}
}
