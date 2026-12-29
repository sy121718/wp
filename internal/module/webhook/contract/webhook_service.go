package webhookcontract

import (
	"context"
)

const (
	EventOrderPaid = "order.paid"
)

type Dispatcher interface {
	DispatchEvent(ctx context.Context, eventType string, payload any) (queued int, err error)
}
