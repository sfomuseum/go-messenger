package messenger

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type stubDeliveryAgent struct {
	fn func(context.Context, *Message) error
}

func (s *stubDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {
	return s.fn(ctx, msg)
}

func TestAsyncDeliveryAgentDrainsOnClose(t *testing.T) {

	var mu sync.Mutex
	received := make([]string, 0, 5)

	stub := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			time.Sleep(15 * time.Millisecond)

			mu.Lock()
			received = append(received, msg.Subject)
			mu.Unlock()

			return nil
		},
	}

	agent, err := NewAsyncDeliveryAgent(context.Background(), stub, &AsyncDeliveryAgentOptions{
		QueueSize: 5,
		Workers:   1,
	})

	if err != nil {
		t.Fatal(err)
	}

	for _, subj := range []string{"a", "b", "c", "d", "e"} {

		req_ctx, cancel := context.WithCancel(context.Background())
		err = agent.DeliverMessage(req_ctx, &Message{To: "alice@example.com", Subject: subj})
		// Cancel immediately to verify delivery does not depend on the caller's request context.
		cancel()

		if err != nil {
			t.Fatalf("enqueue %s failed: %v", subj, err)
		}
	}

	if err := agent.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	if err := agent.Close(context.Background()); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}

	err = agent.DeliverMessage(context.Background(), &Message{To: "alice@example.com", Subject: "after"})

	if !errors.Is(err, ErrAsyncAgentClosed) {
		t.Fatalf("expected ErrAsyncAgentClosed, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(received) != 5 {
		t.Fatalf("expected 5 delivered messages, got %d", len(received))
	}
}

func TestAsyncDeliveryAgentQueueFull(t *testing.T) {

	block := make(chan struct{})

	stub := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			<-block
			return nil
		},
	}

	agent, err := NewAsyncDeliveryAgent(context.Background(), stub, &AsyncDeliveryAgentOptions{
		QueueSize: 1,
		Workers:   1,
	})

	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		close(block)
		_ = agent.Close(context.Background())
	}()

	// First message is picked up by the worker and blocks inside DeliverMessage;
	// wait briefly so the single buffer slot is definitely empty before filling it.
	if err := agent.DeliverMessage(context.Background(), &Message{Subject: "in-flight"}); err != nil {
		t.Fatal(err)
	}

	time.Sleep(20 * time.Millisecond)

	if err := agent.DeliverMessage(context.Background(), &Message{Subject: "queued"}); err != nil {
		t.Fatal(err)
	}

	err = agent.DeliverMessage(context.Background(), &Message{Subject: "overflow"})

	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf("expected ErrQueueFull, got %v", err)
	}
}

func TestAsyncDeliveryAgentRetriesAndOnError(t *testing.T) {

	var calls atomic.Int32
	var reported error
	var mu sync.Mutex

	transient := errors.New("temporary failure")

	stub := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {

			if msg.Subject == "retry-ok" {
				if calls.Add(1) == 1 {
					return transient
				}
				return nil
			}

			return transient
		},
	}

	agent, err := NewAsyncDeliveryAgent(context.Background(), stub, &AsyncDeliveryAgentOptions{
		QueueSize:  4,
		Workers:    1,
		MaxRetries: 1,
		RetryDelay: 5 * time.Millisecond,
		OnError: func(msg *Message, err error) {
			mu.Lock()
			reported = err
			mu.Unlock()
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := agent.DeliverMessage(context.Background(), &Message{Subject: "retry-ok"}); err != nil {
		t.Fatal(err)
	}

	if err := agent.DeliverMessage(context.Background(), &Message{Subject: "retry-fail"}); err != nil {
		t.Fatal(err)
	}

	if err := agent.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	if calls.Load() != 2 {
		t.Fatalf("expected 2 attempts for retry-ok, got %d", calls.Load())
	}

	mu.Lock()
	defer mu.Unlock()

	if !errors.Is(reported, transient) {
		t.Fatalf("expected OnError with %v, got %v", transient, reported)
	}
}

func TestAsyncDeliveryAgentSendTimeout(t *testing.T) {

	var reported error
	var mu sync.Mutex

	stub := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			<-ctx.Done()
			return ctx.Err()
		},
	}

	agent, err := NewAsyncDeliveryAgent(context.Background(), stub, &AsyncDeliveryAgentOptions{
		QueueSize:   2,
		Workers:     1,
		SendTimeout: 25 * time.Millisecond,
		OnError: func(msg *Message, err error) {
			mu.Lock()
			reported = err
			mu.Unlock()
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := agent.DeliverMessage(context.Background(), &Message{Subject: "hang"}); err != nil {
		t.Fatal(err)
	}

	if err := agent.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()

	if !errors.Is(reported, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", reported)
	}
}

func TestAsyncDeliveryAgentCloseTimeout(t *testing.T) {

	release := make(chan struct{})

	stub := &stubDeliveryAgent{
		fn: func(ctx context.Context, msg *Message) error {
			<-release
			return nil
		},
	}

	agent, err := NewAsyncDeliveryAgent(context.Background(), stub, &AsyncDeliveryAgentOptions{
		QueueSize:   2,
		Workers:     1,
		SendTimeout: 5 * time.Second,
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := agent.DeliverMessage(context.Background(), &Message{Subject: "slow"}); err != nil {
		t.Fatal(err)
	}

	close_ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	err = agent.Close(close_ctx)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded from Close, got %v", err)
	}

	close(release)
	_ = agent.Close(context.Background())
}
