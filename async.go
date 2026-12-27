package messenger

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	// DefaultAsyncQueueSize is the default number of messages buffered in memory.
	DefaultAsyncQueueSize = 64
	// DefaultAsyncWorkers is the default number of background delivery workers.
	DefaultAsyncWorkers = 1
	// DefaultAsyncSendTimeout is the default timeout applied to each delivery attempt.
	DefaultAsyncSendTimeout = 15 * time.Second
	// DefaultAsyncRetryDelay is the default pause between retry attempts.
	DefaultAsyncRetryDelay = time.Second
)

var (
	// ErrQueueFull is returned when the async delivery queue is at capacity.
	ErrQueueFull = errors.New("async delivery queue is full")
	// ErrAsyncAgentClosed is returned when DeliverMessage is called after Close.
	ErrAsyncAgentClosed = errors.New("async delivery agent is closed")
)

// AsyncDeliveryAgentOptions configures an `AsyncDeliveryAgent`.
type AsyncDeliveryAgentOptions struct {
	// QueueSize is the maximum number of messages buffered before DeliverMessage returns ErrQueueFull.
	QueueSize int
	// Workers is the number of goroutines draining the queue.
	Workers int
	// SendTimeout is the timeout applied to each individual delivery attempt.
	SendTimeout time.Duration
	// MaxRetries is the number of times to retry a failed delivery after the initial attempt.
	MaxRetries int
	// RetryDelay is the pause between delivery retries.
	RetryDelay time.Duration
	// OnError is called when a message fails after all attempts. Do not log msg.Body if it contains secrets.
	OnError func(*Message, error)
}

// AsyncDeliveryAgent wraps a `DeliveryAgent` with a bounded, in-process background queue.
// It implements `DeliveryAgent` without modifying the interface; call `Close` on the concrete
// type during shutdown to drain queued messages.
type AsyncDeliveryAgent struct {
	agent       DeliveryAgent
	queue       chan *Message
	sendTimeout time.Duration
	maxRetries  int
	retryDelay  time.Duration
	onError     func(*Message, error)

	baseCtx context.Context
	mu      sync.RWMutex
	closed  bool
	wg      sync.WaitGroup
}

// NewAsyncDeliveryAgent returns a started `AsyncDeliveryAgent` wrapping 'agent'.
func NewAsyncDeliveryAgent(ctx context.Context, agent DeliveryAgent, opts *AsyncDeliveryAgentOptions) (*AsyncDeliveryAgent, error) {

	if agent == nil {
		return nil, fmt.Errorf("Delivery agent is nil")
	}

	if ctx == nil {
		ctx = context.Background()
	}

	if opts == nil {
		opts = &AsyncDeliveryAgentOptions{}
	}

	queue_size := opts.QueueSize

	if queue_size <= 0 {
		queue_size = DefaultAsyncQueueSize
	}

	workers := opts.Workers

	if workers <= 0 {
		workers = DefaultAsyncWorkers
	}

	send_timeout := opts.SendTimeout

	if send_timeout <= 0 {
		send_timeout = DefaultAsyncSendTimeout
	}

	max_retries := opts.MaxRetries

	if max_retries < 0 {
		max_retries = 0
	}

	retry_delay := opts.RetryDelay

	if retry_delay <= 0 {
		retry_delay = DefaultAsyncRetryDelay
	}

	a := &AsyncDeliveryAgent{
		agent:       agent,
		queue:       make(chan *Message, queue_size),
		sendTimeout: send_timeout,
		maxRetries:  max_retries,
		retryDelay:  retry_delay,
		onError:     opts.OnError,
		baseCtx:     ctx,
	}

	for range workers {
		a.wg.Add(1)
		go a.worker()
	}

	return a, nil
}

// DeliverMessage enqueues 'msg' without blocking on the underlying delivery agent.
// It returns ErrQueueFull if the buffer is full, or ErrAsyncAgentClosed if Close has been called.
func (a *AsyncDeliveryAgent) DeliverMessage(ctx context.Context, msg *Message) error {

	if msg == nil {
		return fmt.Errorf("Message is nil")
	}

	if ctx != nil {

		if err := ctx.Err(); err != nil {
			return err
		}
	}

	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.closed {
		return ErrAsyncAgentClosed
	}

	select {
	case a.queue <- msg:
		return nil
	default:
		return ErrQueueFull
	}
}

// Close stops accepting new messages and waits until queued messages are delivered or 'ctx' expires.
// Calling Close more than once is safe.
func (a *AsyncDeliveryAgent) Close(ctx context.Context) error {

	a.mu.Lock()

	if !a.closed {
		a.closed = true
		close(a.queue)
	}

	a.mu.Unlock()

	done := make(chan struct{})

	go func() {
		a.wg.Wait()
		close(done)
	}()

	if ctx == nil {
		<-done
		return nil
	}

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *AsyncDeliveryAgent) worker() {

	defer a.wg.Done()

	for msg := range a.queue {
		a.deliver(msg)
	}
}

func (a *AsyncDeliveryAgent) deliver(msg *Message) {

	attempts := a.maxRetries + 1
	var last_err error

	for attempt := range attempts {

		if attempt > 0 {

			timer := time.NewTimer(a.retryDelay)

			select {
			case <-timer.C:
			case <-a.baseCtx.Done():
				timer.Stop()
				a.reportError(msg, a.baseCtx.Err())
				return
			}
		}

		// Use baseCtx (not the caller's request context) so queued mail survives the HTTP response.
		send_ctx, cancel := context.WithTimeout(a.baseCtx, a.sendTimeout)
		err := a.agent.DeliverMessage(send_ctx, msg)
		cancel()

		if err == nil {
			return
		}

		last_err = err
	}

	a.reportError(msg, last_err)
}

func (a *AsyncDeliveryAgent) reportError(msg *Message, err error) {

	if a.onError != nil && err != nil {
		a.onError(msg, err)
	}
}
