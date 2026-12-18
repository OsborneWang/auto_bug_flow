// Package notify creates persisted notifications and pushes them over SSE.
package notify

import (
	"bugflow/internal/events"
	"bugflow/internal/store"
)

// Create persists a notification and broadcasts it. Errors are ignored by
// design: a notification failure must not fail the underlying operation.
func Create(st *store.Store, bus *events.Bus, typ, title, body string, ticketID int64) {
	n, err := st.AddNotification(typ, title, body, ticketID)
	if err != nil || n == nil {
		return
	}
	if bus != nil {
		unread, _ := st.UnreadNotificationCount()
		bus.Publish("notification", map[string]any{"notification": n, "unread": unread})
	}
}
