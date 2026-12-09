package perftrace

import (
	"context"
	"time"
)

type observerKey struct{}

type Observer func(string, time.Duration)

func Reporter(ctx context.Context) Observer {
	observe, _ := ctx.Value(observerKey{}).(Observer)
	return observe
}

func WithObserver(ctx context.Context, observe Observer) context.Context {
	if observe == nil {
		return ctx
	}
	return context.WithValue(ctx, observerKey{}, observe)
}

func Start(ctx context.Context, name string) func() {
	observe, ok := ctx.Value(observerKey{}).(Observer)
	if !ok {
		return func() {}
	}
	start := time.Now()
	return func() { observe(name, time.Since(start)) }
}
