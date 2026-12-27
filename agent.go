// Package messenger provides a URI-registered interface for delivering messages through pluggable backends.
package messenger

import (
	"context"

	"github.com/aaronland/go-roster/v2"
)

// DeliveryAgent defines the interface implemented by message delivery backends.
type DeliveryAgent interface {
	// DeliverMessage delivers 'msg' using the agent's configured backend.
	DeliverMessage(context.Context, *Message) error
}

var registry = roster.NewRegistry[DeliveryAgent]()

// DeliveryAgentInitializationFunc is a factory function that creates a `DeliveryAgent` from a URI.
type DeliveryAgentInitializationFunc = roster.Factory[DeliveryAgent]

// MustRegisterDeliveryAgent registers 'scheme' with 'fn' and panics if registration fails.
func MustRegisterDeliveryAgent(ctx context.Context, scheme string, fn DeliveryAgentInitializationFunc) {

	err := RegisterDeliveryAgent(ctx, scheme, fn)

	if err != nil {
		panic(err)
	}
}

// RegisterDeliveryAgent registers 'scheme' with 'fn' in the package's delivery agent registry.
func RegisterDeliveryAgent(ctx context.Context, scheme string, fn DeliveryAgentInitializationFunc) error {
	return registry.Register(ctx, scheme, fn)
}

// NewDeliveryAgent returns a new `DeliveryAgent` instance created from 'uri'.
func NewDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {
	return registry.New(ctx, uri)
}

// DeliveryAgentSchemes returns the list of registered delivery agent schemes.
func DeliveryAgentSchemes() []string {
	return registry.Schemes(context.Background())
}
