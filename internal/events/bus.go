// Package events provides an in-process pub/sub bus used to fan out SSE events.
package events

import (
	"sync"
	"time"
)

// Event is a single server-sent event payload.
type Event struct {
	ID   uint64 `json:"id"`
	Type string `json:"type"`
	Data any    `json:"data"`
	TS   string `json:"ts"`
}

// Bus fans out events to all active subscribers.
type Bus struct {
	mu     sync.RWMutex
	subs   map[int]chan Event
	nextID uint64
	nextSub int
}

// New creates a new event bus.
func New() *Bus {
	return &Bus{subs: map[int]chan Event{}}
}

// Subscribe registers a subscriber and returns its channel plus a cancel func.
func (b *Bus) Subscribe() (<-chan Event, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nextSub++
	id := b.nextSub
	ch := make(chan Event, 512)
	b.subs[id] = ch
	return ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if c, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(c)
		}
	}
}

// Publish broadcasts an event to all subscribers. Slow subscribers drop events
// rather than blocking the publisher.
func (b *Bus) Publish(typ string, data any) Event {
	b.mu.Lock()
	b.nextID++
	ev := Event{ID: b.nextID, Type: typ, Data: data, TS: time.Now().UTC().Format(time.RFC3339Nano)}
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
			// Drop oldest then retry once so consumers eventually see fresh state.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- ev:
			default:
			}
		}
	}
	b.mu.Unlock()
	return ev
}
