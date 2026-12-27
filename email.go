package messenger

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/aaronland/gomail-sender/v2"
	"github.com/aaronland/gomail/v2"
)

// DefaultEmailContentType is the MIME content type used when none is configured or supplied on a message.
const DefaultEmailContentType = "text/html"

// EmailDeliveryAgent delivers email messages using a gomail-sender backend.
type EmailDeliveryAgent struct {
	DeliveryAgent
	sender      gomail.Sender
	to          string
	from        string
	contentType string
}

func validateEmailContentType(ct string) (string, error) {

	ct = strings.ToLower(strings.TrimSpace(ct))

	switch ct {
	case "text/html", "text/plain":
		return ct, nil
	default:
		return "", fmt.Errorf("Invalid or unsupported email content type %q", ct)
	}
}

// In principle this could also be done with a sync.OnceFunc call but that will
// require that everyone uses Go 1.21 (whose package import changes broke everything)
// which is literally days old as I write this. So maybe a few releases after 1.21

var register_mu = new(sync.RWMutex)
var register_map = map[string]bool{}

func init() {

	ctx := context.Background()
	err := RegisterEmailSchemes(ctx)

	if err != nil {
		panic(err)
	}
}

// RegisterEmailSchemes registers an "email-<scheme>" delivery agent for each registered gomail-sender scheme.
func RegisterEmailSchemes(ctx context.Context) error {

	register_mu.Lock()
	defer register_mu.Unlock()

	for _, uri := range sender.Schemes() {

		s := strings.Replace(uri, "://", "", 1)
		s = fmt.Sprintf("email-%s", s)

		_, exists := register_map[s]

		if exists {
			continue
		}

		err := RegisterDeliveryAgent(ctx, s, NewEmailDeliveryAgent)

		if err != nil {
			return err
		}

		register_map[s] = true
	}

	return nil
}

// NewEmailDeliveryAgent returns a new `EmailDeliveryAgent` configured by 'uri' (with optional "to", "from", and "content-type" query parameters).
func NewEmailDeliveryAgent(ctx context.Context, uri string) (DeliveryAgent, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	u.Scheme = strings.TrimPrefix(u.Scheme, "email-")

	s, err := sender.NewSender(ctx, u.String())

	if err != nil {
		return nil, fmt.Errorf("Failed to create new email sender, %w", err)
	}

	q := u.Query()

	to := q.Get("to")
	from := q.Get("from")
	content_type := DefaultEmailContentType

	if q.Has("content-type") {

		validated, err := validateEmailContentType(q.Get("content-type"))

		if err != nil {
			return nil, err
		}

		content_type = validated
	}

	agent := &EmailDeliveryAgent{
		sender:      s,
		to:          to,
		from:        from,
		contentType: content_type,
	}

	return agent, nil
}

// DeliverMessage sends 'msg' as an email, falling back to the agent's default To, From, and ContentType values when empty.
func (agent *EmailDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {

	to := agent.to
	from := agent.from
	content_type := agent.contentType

	if msg.To != "" {
		to = msg.To
	}

	if msg.From != "" {
		from = msg.From
	}

	if msg.ContentType != "" {

		validated, err := validateEmailContentType(msg.ContentType)

		if err != nil {
			return err
		}

		content_type = validated
	}

	if content_type == "" {
		content_type = DefaultEmailContentType
	}

	gomail_msg := gomail.NewMessage()

	gomail_msg.SetHeader("Subject", msg.Subject)
	gomail_msg.SetHeader("From", from)
	gomail_msg.SetHeader("To", to)

	gomail_msg.SetBody(content_type, msg.Body)

	if err := ctx.Err(); err != nil {
		return err
	}

	// gomail.Send does not accept a context, so run it in a goroutine and wait for either
	// completion or context cancellation. The goroutine exits when the underlying sender returns.
	err_ch := make(chan error, 1)

	go func() {
		err_ch <- gomail.Send(agent.sender, gomail_msg)
	}()

	select {
	case err := <-err_ch:
		if err != nil {
			return fmt.Errorf("Failed to deliver message, %w", err)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
