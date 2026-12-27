package messenger

import (
	"context"
)

// NullDeliveryAgent discards every message without delivering it.
type NullDeliveryAgent struct {
	DeliveryAgent
}

func init() {
	ctx := context.Background()
	MustRegisterDeliveryAgent(ctx, "null", NewNullDeliveryAgent)
}

// NewNullDeliveryAgent returns a new `NullDeliveryAgent`. 'uri' is ignored.
func NewNullDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {

	a := &NullDeliveryAgent{}
	return a, nil
}

// DeliverMessage ignores 'msg' and returns nil.
func (a *NullDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {
	return nil
}
