// Package media defines the domain type for message media attachments.
//
// MediaKey is NOT stored in the app DB in Phase 1. It is kept only
// in-memory by the WhatsApp adapter during download, because persisting
// decryption keys alongside ciphertext metadata would widen the blast
// radius of a database leak.
package media

import "time"

// Media is a media attachment belonging to a message.
type Media struct {
	ID         string
	MessageID  string
	Kind       string // image|video|audio|document|sticker
	MIMEType   string
	URL        string
	DirectPath string
	LocalPath  string
	FileSHA256 []byte
	Size       int64
	CreatedAt  time.Time
}
