package messenger

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDeliveryAgentRegistry(t *testing.T) {

	ctx := context.Background()
	schemes := DeliveryAgentSchemes()

	for _, expected := range []string{"beeep://", "null://", "slack://", "slog://", "stdout://"} {

		if !slices.Contains(schemes, expected) {
			t.Fatalf("expected scheme %q to be registered, got %v", expected, schemes)
		}
	}

	_, err := NewDeliveryAgent(ctx, "doesnotexist://")

	if err == nil {
		t.Fatal("expected error for unregistered scheme")
	}
}

func TestNullDeliveryAgent(t *testing.T) {

	ctx := context.Background()

	agent, err := NewDeliveryAgent(ctx, "null://")

	if err != nil {
		t.Fatal(err)
	}

	msg := &Message{
		To:      "alice@example.com",
		From:    "sender@example.com",
		Subject: "Hello",
		Body:    "World",
	}

	if err := agent.DeliverMessage(ctx, msg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSlogDeliveryAgent(t *testing.T) {

	ctx := context.Background()

	if _, err := NewSlogDeliveryAgent(ctx, "slog://?level=verbose"); err == nil {
		t.Fatal("expected error for invalid log level")
	}

	var buf bytes.Buffer
	orig := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})))
	defer slog.SetDefault(orig)

	agent, err := NewSlogDeliveryAgent(ctx, "slog://?level=warn")

	if err != nil {
		t.Fatal(err)
	}

	msg := &Message{
		To:      "alice@example.com",
		From:    "sender@example.com",
		Subject: "Alert",
		Body:    "  hello from slog  \n",
	}

	if err := agent.DeliverMessage(ctx, msg); err != nil {
		t.Fatal(err)
	}

	out := buf.String()

	for _, want := range []string{"level=WARN", "hello from slog", "subject=Alert", "to=alice@example.com", "from=sender@example.com"} {

		if !strings.Contains(out, want) {
			t.Fatalf("expected log output to contain %q, got %q", want, out)
		}
	}
}

func TestMultiDeliveryAgent(t *testing.T) {

	ctx := context.Background()

	var count atomic.Int32

	a1 := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			count.Add(1)
			return nil
		},
	}

	a2 := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			count.Add(1)
			return nil
		},
	}

	multi, err := NewMultiDeliveryAgent(ctx, a1, a2)

	if err != nil {
		t.Fatal(err)
	}

	if err := multi.DeliverMessage(ctx, &Message{Subject: "test"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if count.Load() != 2 {
		t.Fatalf("expected 2 deliveries, got %d", count.Load())
	}

	boom := errors.New("delivery failed")

	failing := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			return boom
		},
	}

	multi_fail, err := NewMultiDeliveryAgent(ctx, failing)

	if err != nil {
		t.Fatal(err)
	}

	err = multi_fail.DeliverMessage(ctx, &Message{Subject: "fail"})

	if !errors.Is(err, boom) {
		t.Fatalf("expected error wrapping %v, got %v", boom, err)
	}

	if _, err := NewMultiDeliveryAgentWithURIs(ctx, "null://", "unknown://"); err == nil {
		t.Fatal("expected error for unknown URI")
	}

	multi_uris, err := NewMultiDeliveryAgentWithURIs(ctx, "null://", "null://")

	if err != nil {
		t.Fatal(err)
	}

	if err := multi_uris.DeliverMessage(ctx, &Message{Subject: "ok"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEmailDeliveryAgentNull(t *testing.T) {

	ctx := context.Background()

	agent, err := NewDeliveryAgent(ctx, "email-null://?to=default@example.com&from=sender@example.com")

	if err != nil {
		t.Fatal(err)
	}

	msg := &Message{
		Subject: "Test",
		Body:    "<p>Hello</p>",
	}

	if err := agent.DeliverMessage(ctx, msg); err != nil {
		t.Fatalf("unexpected error with default addresses: %v", err)
	}

	msg_override := &Message{
		To:      "override@example.com",
		From:    "other@example.com",
		Subject: "Test Override",
		Body:    "<p>Hello again</p>",
	}

	if err := agent.DeliverMessage(ctx, msg_override); err != nil {
		t.Fatalf("unexpected error with overridden addresses: %v", err)
	}

	canceled_ctx, cancel := context.WithCancel(ctx)
	cancel()

	err = agent.DeliverMessage(canceled_ctx, msg)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if _, err := NewDeliveryAgent(ctx, "email-null://?content-type=text/xml"); err == nil {
		t.Fatal("expected error for unsupported URI content-type")
	}

	plain_agent, err := NewDeliveryAgent(ctx, "email-null://?to=default@example.com&from=sender@example.com&content-type=text/plain")

	if err != nil {
		t.Fatalf("unexpected error creating text/plain agent: %v", err)
	}

	if err := plain_agent.DeliverMessage(ctx, &Message{Subject: "Plain", Body: "Hello"}); err != nil {
		t.Fatalf("unexpected error delivering text/plain: %v", err)
	}

	if err := plain_agent.DeliverMessage(ctx, &Message{Subject: "HTML Override", Body: "<p>Hello</p>", ContentType: "text/html"}); err != nil {
		t.Fatalf("unexpected error overriding content type: %v", err)
	}

	if err := plain_agent.DeliverMessage(ctx, &Message{Subject: "Bad", Body: "Hello", ContentType: "text/xml"}); err == nil {
		t.Fatal("expected error for unsupported message ContentType")
	}
}

func TestStdoutDeliveryAgent(t *testing.T) {

	ctx := context.Background()

	agent, err := NewDeliveryAgent(ctx, "stdout://")

	if err != nil {
		t.Fatal(err)
	}

	if err := agent.DeliverMessage(ctx, &Message{Body: "stdout test"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
