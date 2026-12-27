package messenger

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

// SlogDeliveryAgent delivers messages by writing them to the default slog logger.
type SlogDeliveryAgent struct {
	DeliveryAgent
	level slog.Level
}

func init() {
	ctx := context.Background()
	MustRegisterDeliveryAgent(ctx, "slog", NewSlogDeliveryAgent)
}

// NewSlogDeliveryAgent returns a new `SlogDeliveryAgent` configured by 'uri' (optional "level": debug, info, warn, error).
func NewSlogDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {

	level := slog.LevelInfo

	u, err := url.Parse(uri)

	if err != nil {
		return nil, err
	}

	q := u.Query()

	if q.Has("level") {

		switch strings.ToLower(q.Get("level")) {
		case "debug":
			level = slog.LevelDebug
		case "info":
			level = slog.LevelInfo
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		default:
			return nil, fmt.Errorf("Invalid or unsupported log level")
		}
	}

	a := &SlogDeliveryAgent{
		level: level,
	}

	return a, nil
}

// DeliverMessage logs 'msg' at the agent's configured slog level.
func (a *SlogDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {

	args := make([]any, 0)

	if msg.Subject != "" {
		args = append(args, "subject", msg.Subject)
	}

	if msg.To != "" {
		args = append(args, "to", msg.To)
	}

	if msg.From != "" {
		args = append(args, "from", msg.From)
	}

	logger := slog.Default()
	logger.Log(ctx, a.level, strings.TrimSpace(msg.Body), args...)
	return nil
}
