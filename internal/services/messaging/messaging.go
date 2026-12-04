// Package messaging is the application service for sending and
// receiving WhatsApp messages. It sits above the Engine interface
// (internal/infrastructure/whatsapp) and the app database Store, and
// owns the persist-then-ACK path: HandleEvent persists an inbound
// message (or receipt) and returns an error on failure, so the
// adapter — which returns the handler's bool as the persistence ACK —
// does NOT ACK a message that was not durably stored. WhatsApp may
// then redeliver it, and the Store deduplicates on
// (chat_id, protocol_id), so a redelivery is a no-op.
package messaging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"auric/internal/domain/message"
	"auric/internal/infrastructure/database"
	"auric/internal/infrastructure/whatsapp"
)

// Service sends messages through the Engine and persists inbound and
// outbound messages in the Store.
type Service struct {
	Engine whatsapp.Engine
	Store  *database.Store
	Log    *slog.Logger
}

// New builds a Service. A nil Log falls back to slog.Default.
func New(engine whatsapp.Engine, store *database.Store, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{Engine: engine, Store: store, Log: log}
}

// SendText validates, sends a text message via the Engine, and then
// persists the outbound message. The returned message carries the
// server protocol ID; its app ID is "chatID:protocolID". If the
// persist fails, the message was still sent — the error is returned
// together with the sent message so the caller can retry the persist
// instead of silently losing the record.
func (s *Service) SendText(ctx context.Context, to, body string) (message.Message, error) {
	if strings.TrimSpace(body) == "" {
		return message.Message{}, fmt.Errorf("messaging: send: message body must not be empty")
	}
	if err := validateJID(to); err != nil {
		return message.Message{}, fmt.Errorf("messaging: send: %w", err)
	}
	sent, err := s.Engine.SendMessage(ctx, to, message.Message{ChatID: to, Body: body, Type: message.TypeText})
	if err != nil {
		return message.Message{}, fmt.Errorf("messaging: send to %s: %w", to, err)
	}
	now := time.Now()
	out := message.Message{
		ID:         sent.ChatID + ":" + sent.ProtocolID,
		ProtocolID: sent.ProtocolID,
		ChatID:     sent.ChatID,
		IsFromMe:   true,
		Type:       message.TypeText,
		Body:       body,
		Timestamp:  sent.Timestamp,
		CreatedAt:  now,
	}
	if out.Timestamp.IsZero() {
		out.Timestamp = now
	}
	if err := s.Store.SaveMessage(ctx, out); err != nil {
		s.Log.Error("messaging: outbound message sent but persist failed", "chat_id", to, "protocol_id", sent.ProtocolID, "error", err)
		return out, fmt.Errorf("messaging: send to %s: persist outbound message: %w", to, err)
	}
	return out, nil
}

// HandleEvent is the processor handler for inbound events. For
// Message events it persists the message (deduplicated by the Store
// on (chat_id, protocol_id)) and returns an error on failure, so the
// adapter does NOT ACK. For Receipt events it persists the receipt.
// All other kinds are logged at Debug and return nil.
func (s *Service) HandleEvent(ctx context.Context, ev whatsapp.Event) error {
	switch ev.Kind {
	case whatsapp.EventMessage:
		if ev.Message == nil {
			return fmt.Errorf("messaging: handle event: message event without a message")
		}
		m := *ev.Message
		if m.ID == "" && m.ChatID != "" && m.ProtocolID != "" {
			m.ID = m.ChatID + ":" + m.ProtocolID
		}
		if m.ID == "" {
			// No protocol id (should not happen for real messages):
			// give it a random local id so the Store's ID column is
			// still unique; the message is stored, not dropped.
			m.ID = "local:" + randomHex(16)
		}
		if m.Type == "" {
			m.Type = message.TypeUnknown
		}
		if err := s.Store.SaveMessage(ctx, m); err != nil {
			return fmt.Errorf("messaging: handle event: persist message %s: %w", m.ID, err)
		}
		return nil
	case whatsapp.EventReceipt:
		if ev.Receipt == nil {
			return fmt.Errorf("messaging: handle event: receipt event without a receipt")
		}
		if err := s.Store.SaveReceipt(ctx, *ev.Receipt); err != nil {
			return fmt.Errorf("messaging: handle event: persist receipt for %s: %w", ev.Receipt.MessageID, err)
		}
		return nil
	default:
		s.Log.Debug("messaging: ignoring non-message event", "kind", ev.Kind, "chat_id", ev.ChatID)
		return nil
	}
}

// MarkRead sends a read receipt for ids in chatID via the Engine.
func (s *Service) MarkRead(ctx context.Context, chatID string, ids []string) error {
	if err := validateJID(chatID); err != nil {
		return fmt.Errorf("messaging: mark read: %w", err)
	}
	if len(ids) == 0 {
		return fmt.Errorf("messaging: mark read: no message ids given")
	}
	if err := s.Engine.MarkRead(ctx, chatID, ids); err != nil {
		return fmt.Errorf("messaging: mark read in %s: %w", chatID, err)
	}
	return nil
}

// ListMessages returns messages for a chat in chronological order.
func (s *Service) ListMessages(ctx context.Context, chatID string, limit, offset int) ([]message.Message, error) {
	msgs, err := s.Store.ListMessages(ctx, chatID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("messaging: list messages in %s: %w", chatID, err)
	}
	return msgs, nil
}

// validateJID checks that s looks like a WhatsApp JID
// ("user@server", e.g. "123@s.whatsapp.net" or "123@g.us"). It does
// not import whatsmeow: this package must stay protocol-free.
func validateJID(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return fmt.Errorf("empty JID")
	}
	if strings.ContainsAny(s, " \t\n") {
		return fmt.Errorf("invalid JID %q: must not contain whitespace", s)
	}
	parts := strings.Split(s, "@")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("invalid JID %q: want \"user@server\"", s)
	}
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is effectively impossible; fall back to
		// a timestamp so the id is still unique-ish, never empty.
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
