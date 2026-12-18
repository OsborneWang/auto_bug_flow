package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// ErrAttachmentInvalid is returned when an attachment id does not exist, belongs
// to a different ticket, or has already been linked to another message.
var ErrAttachmentInvalid = errors.New("附件不存在、不属于该工单或已被使用")

// Attachment describes an uploaded image associated with a ticket message.
type Attachment struct {
	ID        int64  `json:"id"`
	TicketID  int64  `json:"ticket_id"`
	MessageID int64  `json:"message_id"`
	Filename  string `json:"filename"`
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	FilePath  string `json:"-"`
	URL       string `json:"url"`
	CreatedAt string `json:"created_at"`
}

func attachmentURL(id int64) string {
	return fmt.Sprintf("/api/v1/attachments/%d/content", id)
}

func scanAttachment(sc interface{ Scan(...any) error }) (*Attachment, error) {
	a := &Attachment{}
	if err := sc.Scan(&a.ID, &a.TicketID, &a.MessageID, &a.Filename, &a.MimeType, &a.SizeBytes, &a.FilePath, &a.CreatedAt); err != nil {
		return nil, err
	}
	a.URL = attachmentURL(a.ID)
	return a, nil
}

// AddAttachment inserts an uploaded attachment row and returns it with id/url.
func (s *Store) AddAttachment(a *Attachment) (*Attachment, error) {
	if a.CreatedAt == "" {
		a.CreatedAt = Now()
	}
	res, err := s.db.Exec(`INSERT INTO attachments(ticket_id, message_id, filename, mime_type, size_bytes, file_path, created_at) VALUES(?,?,?,?,?,?,?)`,
		a.TicketID, a.MessageID, a.Filename, a.MimeType, a.SizeBytes, a.FilePath, a.CreatedAt)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	a.ID = id
	a.URL = attachmentURL(id)
	return a, nil
}

// GetAttachment loads a single attachment by id.
func (s *Store) GetAttachment(id int64) (*Attachment, error) {
	a, err := scanAttachment(s.db.QueryRow(`SELECT id, ticket_id, message_id, filename, mime_type, size_bytes, file_path, created_at FROM attachments WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return a, err
}

// ListAttachmentsByMessage returns all attachments linked to a message.
func (s *Store) ListAttachmentsByMessage(messageID int64) ([]Attachment, error) {
	rows, err := s.db.Query(`SELECT id, ticket_id, message_id, filename, mime_type, size_bytes, file_path, created_at FROM attachments WHERE message_id=? ORDER BY id ASC`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// AddMessageWithAttachments inserts a ticket message in one transaction and
// atomically links the given unattached attachment ids to it.
func (s *Store) AddMessageWithAttachments(ticketID int64, role, content string, runID int64, kind, meta string, attachmentIDs []int64) (*TicketMessage, error) {
	if kind == "" {
		kind = "discussion"
	}
	if meta == "" {
		meta = "{}"
	}
	now := Now()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO ticket_messages(ticket_id, role, content, run_id, kind, meta, created_at) VALUES(?,?,?,?,?,?,?)`,
		ticketID, role, content, runID, kind, meta, now)
	if err != nil {
		return nil, err
	}
	msgID, _ := res.LastInsertId()
	for _, aid := range attachmentIDs {
		r, err := tx.Exec(`UPDATE attachments SET message_id=? WHERE id=? AND ticket_id=? AND message_id=0`, msgID, aid, ticketID)
		if err != nil {
			return nil, err
		}
		n, _ := r.RowsAffected()
		if n == 0 {
			return nil, ErrAttachmentInvalid
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	m := &TicketMessage{ID: msgID, TicketID: ticketID, Role: role, Content: content, RunID: runID, Kind: kind, Meta: meta, CreatedAt: now}
	if len(attachmentIDs) > 0 {
		atts, aerr := s.ListAttachmentsByMessage(msgID)
		if aerr == nil {
			m.Attachments = atts
		}
	}
	return m, nil
}
