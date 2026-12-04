// Package message defines the domain types for WhatsApp messages and
// receipts. These are plain Go structs with string JIDs — no protobuf
// types leak into the domain layer.
package message

import "time"

// Type is the kind of a message.
type Type string

const (
	TypeText     Type = "text"
	TypeImage    Type = "image"
	TypeVideo    Type = "video"
	TypeAudio    Type = "audio"
	TypeDocument Type = "document"
	TypeSticker  Type = "sticker"
	TypeLocation Type = "location"
	TypeContact  Type = "contact"
	TypePoll     Type = "poll"
	TypeUnknown  Type = "unknown"
)

// Message is an application-level chat message.
type Message struct {
	ID         string // app id: "chatID:protocolID" or uuid for outbound before ack
	ProtocolID string
	ChatID     string // JID string, e.g. "123@s.whatsapp.net" or "123@g.us"
	SenderID   string
	IsFromMe   bool
	Type       Type
	Body       string
	QuotedID   string
	Timestamp  time.Time
	IsEdited   bool
	IsRevoked  bool
	CreatedAt  time.Time
}

// Receipt records a delivery/read/played acknowledgement for a message.
type Receipt struct {
	MessageID string
	ChatID    string
	SenderID  string
	Kind      string // delivered|read|played
	Timestamp time.Time
}
