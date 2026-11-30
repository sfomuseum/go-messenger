package messenger

import (
	"context"

	"github.com/aaronland/go-roster/v2"
)

type DeliveryAgent interface {
	DeliverMessage(context.Context, *Message) error
}

var registry = roster.NewRegistry[DeliveryAgent]()

type DeliveryAgentInitializationFunc = roster.Factory[DeliveryAgent]

func MustRegisterDeliveryAgent(ctx context.Context, scheme string, fn DeliveryAgentInitializationFunc) {

	err := RegisterDeliveryAgent(ctx, scheme, fn)

	if err != nil {
		panic(err)
	}
}

func RegisterDeliveryAgent(ctx context.Context, scheme string, fn DeliveryAgentInitializationFunc) error {
	return registry.Register(ctx, scheme, fn)
}

func NewDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {
	return registry.New(ctx, uri)
}

func DeliveryAgentSchemes() []string {
	return registry.Schemes(context.Background())
}
