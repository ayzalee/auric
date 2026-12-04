// Package contact defines the domain type for a WhatsApp contact.
// Plain Go struct with string JIDs — no protobuf types leak here.
package contact

import "time"

// Contact is an address-book / WhatsApp contact.
type Contact struct {
	JID        string
	LID        string
	PushName   string
	FullName   string
	ShortName  string
	IsBusiness bool
	UpdatedAt  time.Time
}
