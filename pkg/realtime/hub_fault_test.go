package realtime

import (
	"context"
	"errors"
	"testing"
)

type failingSubscribeBroker struct {
	err error
}

func (f failingSubscribeBroker) Publish(context.Context, Envelope) error { return nil }
func (f failingSubscribeBroker) Subscribe(context.Context, func(Envelope)) error {
	return f.err
}
func (f failingSubscribeBroker) Close() error { return nil }

func TestNewReturnsErrorWhenBrokerSubscribeFails(t *testing.T) {
	sentinel := errors.New("subscribe denied")
	hub, err := New(Config{Broker: failingSubscribeBroker{err: sentinel}})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Broker.Subscribe 失败时 New 必须返回错误，实际 %v", err)
	}
	if hub != nil {
		t.Fatalf("失败时不应返回半成品 Hub")
	}
}
