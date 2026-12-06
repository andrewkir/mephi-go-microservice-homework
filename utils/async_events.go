package utils

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"go-microservice/models"
)

type event struct {
	audit  models.AuditEvent
	method string
	status int
	reason string
}

type AsyncEvents struct {
	queue   chan event
	done    chan struct{}
	dropped atomic.Uint64
	cancel  context.CancelFunc
}

func NewAsyncEvents(writeAudit func(context.Context, models.AuditEvent) error) *AsyncEvents {
	ctx, cancel := context.WithCancel(context.Background())
	events := &AsyncEvents{
		queue:  make(chan event, 256),
		done:   make(chan struct{}),
		cancel: cancel,
	}
	go events.process(ctx, writeAudit)
	return events
}

func (e *AsyncEvents) UserChanged(action string, id int) {
	e.enqueue(event{audit: models.AuditEvent{Action: action, UserID: id, OccurredAt: time.Now().UTC()}})
}

func (e *AsyncEvents) RequestFailed(method string, status int, reason string) {
	e.enqueue(event{method: method, status: status, reason: reason})
}

func (e *AsyncEvents) enqueue(event event) {
	select {
	case e.queue <- event:
	default:
		e.dropped.Add(1)
	}
}

func (e *AsyncEvents) process(ctx context.Context, writeAudit func(context.Context, models.AuditEvent) error) {
	defer close(e.done)
	for event := range e.queue {
		if ctx.Err() != nil {
			return
		}
		if event.reason != "" {
			slog.Warn("user API request failed", "method", event.method, "status", event.status, "reason", event.reason)
			continue
		}
		slog.Info("audit", "action", event.audit.Action, "user_id", event.audit.UserID)
		slog.Info("notification simulated", "action", event.audit.Action, "user_id", event.audit.UserID)
		if writeAudit != nil {
			writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := writeAudit(writeCtx, event.audit)
			cancel()
			if err != nil {
				slog.Error("S3 audit write failed", "action", event.audit.Action, "user_id", event.audit.UserID, "error", err)
			}
		}
	}
}

func (e *AsyncEvents) Close(ctx context.Context) error {
	defer e.cancel()
	close(e.queue)
	select {
	case <-e.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	if dropped := e.dropped.Load(); dropped > 0 {
		slog.Warn("async event queue was full", "dropped_events", dropped)
	}
	return nil
}
