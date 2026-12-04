// Package whatsapp is the ONLY package in Auric that may import
// go.mau.fi/whatsmeow (and its subpackages). It owns the boundary
// between the WhatsApp Web protocol library and the rest of the app.
//
// The boundary has two rules:
//
//  1. No protobuf or whatsmeow type leaks above this package. The
//     Engine interface and the Event types below are plain Go structs
//     with string JIDs; the adapter in whatsmeow.go translates to and
//     from whatsmeow types internally.
//
//  2. Persistence ACK: the adapter registers its event handler with
//     whatsmeow's AddEventHandlerWithSuccessStatus. The bool the
//     handler returns is the persistence ACK WhatsApp uses to decide
//     whether a message was durably stored. The adapter returns true
//     ONLY after every registered handler has returned true — the
//     event processor (which persists the message first) is one of
//     those handlers, so a message is ACKed only after it is durably
//     stored. A handler returning false (e.g. the store write failed)
//     makes the adapter return false, so WhatsApp does not consider
//     the message handled and may redeliver it.
//
// Media download is NOT part of the Engine interface in Phase 1: there
// is deliberately no Download method here. Media download is not yet
// implemented.
package whatsapp

import (
	"context"
	"time"

	"auric/internal/domain/message"
)

// EventKind is the kind of an inbound event.
type EventKind string

const (
	EventMessage      EventKind = "message"
	EventReceipt      EventKind = "receipt"
	EventPresence     EventKind = "presence"
	EventConnected    EventKind = "connected"
	EventDisconnected EventKind = "disconnected"
	EventLoggedOut    EventKind = "logged_out"
	EventQR           EventKind = "qr"
	EventPairSuccess  EventKind = "pair_success"
	EventHistorySync  EventKind = "history_sync"
)

// Event is a typed inbound event from the WhatsApp adapter. It carries
// no whatsmeow or protobuf types.
type Event struct {
	Kind    EventKind
	Message *message.Message
	Receipt *message.Receipt
	ChatID  string
	QRCode  string
	Reason  string // for disconnected/logged_out
	At      time.Time
}

// SentMessage is the result of sending a message: the server-assigned
// protocol ID and timestamp.
type SentMessage struct {
	ProtocolID string
	ChatID     string
	Timestamp  time.Time
}

// Engine is the ONLY whatsmeow boundary: the single interface the rest
// of Auric uses to talk to WhatsApp. The whatsmeow adapter
// (WhatsmeowEngine) is the only implementation in non-test code.
type Engine interface {
	Connect(ctx context.Context) error
	Disconnect() error
	IsConnected() bool
	IsLoggedIn() bool
	QRChannel(ctx context.Context) (<-chan string, error) // emits QR code strings
	PairWithCode(ctx context.Context, phone string) (string, error)
	Logout(ctx context.Context) error
	SendMessage(ctx context.Context, to string, msg message.Message) (SentMessage, error)
	MarkRead(ctx context.Context, chatID string, ids []string) error
	SendPresence(ctx context.Context, available bool) error
	AddHandler(fn func(ctx context.Context, ev Event) bool) // return true = handled/stored (ACK), false = not stored, do not ACK
	Close() error
}

// Compile-time check that the whatsmeow adapter implements Engine.
var _ Engine = (*WhatsmeowEngine)(nil)
