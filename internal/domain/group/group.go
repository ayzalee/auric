// Package group defines the domain type for a WhatsApp group.
// Plain Go struct with string JIDs — no protobuf types leak here.
package group

import "time"

// Group is a WhatsApp group chat.
type Group struct {
	JID          string
	Name         string
	Description  string
	Participants []string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
