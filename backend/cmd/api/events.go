package main

import (
	"context"

	"sakulab/internal/transport"
)

// An empty cleanup function keeps startup identical until module 08.
func startEvents(ctx context.Context, h *transport.API) func() {
	return func() {}
}
