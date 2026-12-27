package messenger

import (
	"context"
	"fmt"
)

// StdoutDeliveryAgent delivers messages by printing their body to standard output.
type StdoutDeliveryAgent struct {
	DeliveryAgent
}

func init() {
	ctx := context.Background()
	MustRegisterDeliveryAgent(ctx, "stdout", NewStdoutDeliveryAgent)
}

// NewStdoutDeliveryAgent returns a new `StdoutDeliveryAgent`. 'uri' is ignored.
func NewStdoutDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {

	a := &StdoutDeliveryAgent{}
	return a, nil
}

// DeliverMessage prints the body of 'msg' to standard output.
func (a *StdoutDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {
	fmt.Println(msg.Body)
	return nil
}
