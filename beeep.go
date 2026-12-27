package messenger

import (
	"context"

	"github.com/gen2brain/beeep"
)

// BeeepDeliveryAgent delivers messages as desktop alerts using the beeep package.
type BeeepDeliveryAgent struct {
	DeliveryAgent
}

func init() {
	ctx := context.Background()
	MustRegisterDeliveryAgent(ctx, "beeep", NewBeeepDeliveryAgent)
}

// NewBeeepDeliveryAgent returns a new `BeeepDeliveryAgent`. 'uri' is ignored.
func NewBeeepDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {

	a := &BeeepDeliveryAgent{}
	return a, nil
}

// DeliverMessage displays 'msg' as a desktop alert.
func (a *BeeepDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {
	return beeep.Alert(msg.Subject, msg.Body, "assets/information.png")
}
