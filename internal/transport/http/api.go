// Package http — Phase 2 chat API.
//
// The endpoints in this file are the HTTP surface for the chat API:
// send a text message, list chats / messages / contacts, and mark
// messages read. They sit above two narrow interfaces defined here —
// MessageSender (implemented by *messaging.Service) and StoreReader
// (implemented in bootstrap by an adapter over *database.Store) — so
// this package never imports the database package or any protocol
// type. All routes are registered through the same api middleware
// chain as /api/v1/status (1 MB body limit, Bearer auth when
// AURIC_AUTH_TOKEN is configured).
package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"auric/internal/domain/contact"
	"auric/internal/domain/message"
)

// MessageSender is the messaging surface the chat API needs.
// *messaging.Service implements it.
type MessageSender interface {
	SendText(ctx context.Context, to, body string) (message.Message, error)
	MarkRead(ctx context.Context, chatID string, ids []string) error
	ListMessages(ctx context.Context, chatID string, limit, offset int) ([]message.Message, error)
}

// Chat is the chat shape the API returns. It mirrors the stored chat
// (database.Chat) field-for-field, but lives here so this package does
// not import the database package; bootstrap converts between them.
type Chat struct {
	ID            string    `json:"id"`
	JID           string    `json:"jid"`
	Type          string    `json:"type"`
	Name          string    `json:"name"`
	LastMessageID string    `json:"last_message_id"`
	UnreadCount   int       `json:"unread_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// StoreReader is the read surface the chat API needs for chats and
// contacts. bootstrap adapts *database.Store to it.
type StoreReader interface {
	ListChats(ctx context.Context, limit, offset int) ([]Chat, error)
	ListContacts(ctx context.Context, limit, offset int) ([]contact.Contact, error)
}

// Option configures a Server.
type Option func(*Server)

// WithAPI wires the chat API dependencies into the server. It must be
// passed to New; without it the API handlers answer 503 (messaging /
// store unavailable) instead of failing the server build.
func WithAPI(sender MessageSender, reader StoreReader) Option {
	return func(s *Server) {
		s.sender = sender
		s.reader = reader
	}
}

// SetAPI wires (or replaces) the chat API dependencies after New.
// The routes are registered unconditionally in routes(), and the
// handlers check these fields per request, so SetAPI works at any
// time before traffic arrives.
func (s *Server) SetAPI(sender MessageSender, reader StoreReader) {
	s.sender = sender
	s.reader = reader
}

// --- JSON shapes (snake_case, matching statusResponse) ---

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

type messageResponse struct {
	ID         string    `json:"id"`
	ProtocolID string    `json:"protocol_id"`
	ChatID     string    `json:"chat_id"`
	SenderID   string    `json:"sender_id"`
	IsFromMe   bool      `json:"is_from_me"`
	Type       string    `json:"type"`
	Body       string    `json:"body"`
	QuotedID   string    `json:"quoted_id"`
	Timestamp  time.Time `json:"timestamp"`
	IsEdited   bool      `json:"is_edited"`
	IsRevoked  bool      `json:"is_revoked"`
	CreatedAt  time.Time `json:"created_at"`
}

func toMessageResponse(m message.Message) messageResponse {
	return messageResponse{
		ID:         m.ID,
		ProtocolID: m.ProtocolID,
		ChatID:     m.ChatID,
		SenderID:   m.SenderID,
		IsFromMe:   m.IsFromMe,
		Type:       string(m.Type),
		Body:       m.Body,
		QuotedID:   m.QuotedID,
		Timestamp:  m.Timestamp,
		IsEdited:   m.IsEdited,
		IsRevoked:  m.IsRevoked,
		CreatedAt:  m.CreatedAt,
	}
}

type contactResponse struct {
	JID        string    `json:"jid"`
	LID        string    `json:"lid"`
	PushName   string    `json:"push_name"`
	FullName   string    `json:"full_name"`
	ShortName  string    `json:"short_name"`
	IsBusiness bool      `json:"is_business"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func toContactResponse(c contact.Contact) contactResponse {
	return contactResponse{
		JID:        c.JID,
		LID:        c.LID,
		PushName:   c.PushName,
		FullName:   c.FullName,
		ShortName:  c.ShortName,
		IsBusiness: c.IsBusiness,
		UpdatedAt:  c.UpdatedAt,
	}
}

type listResponse struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Count  int `json:"count"`
}

// --- pagination ---

const (
	defaultLimit = 50
	maxLimit     = 200
)

// parsePagination reads limit/offset from the query string. limit
// defaults to 50 and is capped at 200; offset defaults to 0.
// Non-integer values, limit < 1 and offset < 0 are 400s.
func parsePagination(r *http.Request) (limit, offset int, err error) {
	limit = defaultLimit
	offset = 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil {
			return 0, 0, fmt.Errorf("invalid limit %q: must be an integer", v)
		}
		if n < 1 {
			return 0, 0, fmt.Errorf("invalid limit %q: must be at least 1", v)
		}
		if n > maxLimit {
			n = maxLimit
		}
		limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil {
			return 0, 0, fmt.Errorf("invalid offset %q: must be an integer", v)
		}
		if n < 0 {
			return 0, 0, fmt.Errorf("invalid offset %q: must be at least 0", v)
		}
		offset = n
	}
	return limit, offset, nil
}

// validateJID mirrors messaging.validateJID (unexported there): a
// JID is "user@server" with no whitespace. The API validates early so
// a bad JID is a 400 here, not a 502 from the engine.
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

// isValidationError reports whether err came from request validation
// (empty body / bad JID / no ids) rather than from the engine or the
// store, so handlers can map it to 400 instead of 502/500.
func isValidationError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "must not be empty") ||
		strings.Contains(msg, "invalid JID") ||
		strings.Contains(msg, "empty JID") ||
		strings.Contains(msg, "no message ids given")
}

// --- handlers ---

type sendMessageRequest struct {
	To   string `json:"to"`
	Body string `json:"body"`
}

// handleSendMessage: POST /api/v1/messages
// 201 with the sent message on success; 400 on empty body / bad JID;
// 503 when messaging is unavailable; 502 when the engine send fails;
// 500 when the message was sent but could not be persisted.
func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	if s.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "messaging unavailable")
		return
	}
	var req sendMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if strings.TrimSpace(req.Body) == "" {
		writeError(w, http.StatusBadRequest, "message body must not be empty")
		return
	}
	if err := validateJID(req.To); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sent, err := s.sender.SendText(r.Context(), req.To, req.Body)
	if err != nil {
		if isValidationError(err) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.Contains(err.Error(), "persist") {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("message sent but persist failed: %v", err))
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Sprintf("failed to send message: %v", err))
		return
	}
	writeJSON(w, http.StatusCreated, toMessageResponse(sent))
}

// handleListChats: GET /api/v1/chats?limit&offset
func (s *Server) handleListChats(w http.ResponseWriter, r *http.Request) {
	if s.reader == nil {
		writeError(w, http.StatusServiceUnavailable, "store unavailable")
		return
	}
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	chats, err := s.reader.ListChats(r.Context(), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to list chats: %v", err))
		return
	}
	if chats == nil {
		chats = []Chat{}
	}
	writeJSON(w, http.StatusOK, struct {
		Chats []Chat `json:"chats"`
		listResponse
	}{Chats: chats, listResponse: listResponse{Limit: limit, Offset: offset, Count: len(chats)}})
}

// handleListChatMessages: GET /api/v1/chats/{id}/messages?limit&offset
// Messages are chronological (oldest first), as messaging.ListMessages
// returns them.
func (s *Server) handleListChatMessages(w http.ResponseWriter, r *http.Request) {
	if s.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "messaging unavailable")
		return
	}
	chatID := r.PathValue("id")
	if strings.TrimSpace(chatID) == "" {
		writeError(w, http.StatusBadRequest, "chat id must not be empty")
		return
	}
	if err := validateJID(chatID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	msgs, err := s.sender.ListMessages(r.Context(), chatID, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to list messages: %v", err))
		return
	}
	out := make([]messageResponse, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toMessageResponse(m))
	}
	writeJSON(w, http.StatusOK, struct {
		ChatID   string            `json:"chat_id"`
		Messages []messageResponse `json:"messages"`
		listResponse
	}{ChatID: chatID, Messages: out, listResponse: listResponse{Limit: limit, Offset: offset, Count: len(out)}})
}

// handleListContacts: GET /api/v1/contacts?limit&offset
func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	if s.reader == nil {
		writeError(w, http.StatusServiceUnavailable, "store unavailable")
		return
	}
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	contacts, err := s.reader.ListContacts(r.Context(), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("failed to list contacts: %v", err))
		return
	}
	out := make([]contactResponse, 0, len(contacts))
	for _, c := range contacts {
		out = append(out, toContactResponse(c))
	}
	writeJSON(w, http.StatusOK, struct {
		Contacts []contactResponse `json:"contacts"`
		listResponse
	}{Contacts: out, listResponse: listResponse{Limit: limit, Offset: offset, Count: len(out)}})
}

type markReadRequest struct {
	IDs []string `json:"ids"`
}

// handleMarkRead: POST /api/v1/chats/{id}/read
// 400 when ids is empty; 502 when the engine mark-read fails.
func (s *Server) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	if s.sender == nil {
		writeError(w, http.StatusServiceUnavailable, "messaging unavailable")
		return
	}
	chatID := r.PathValue("id")
	if strings.TrimSpace(chatID) == "" {
		writeError(w, http.StatusBadRequest, "chat id must not be empty")
		return
	}
	if err := validateJID(chatID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var req markReadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids must not be empty")
		return
	}
	if err := s.sender.MarkRead(r.Context(), chatID, req.IDs); err != nil {
		if isValidationError(err) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusBadGateway, fmt.Sprintf("failed to mark messages read: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"chat_id":     chatID,
		"marked_read": len(req.IDs),
		"ids":         req.IDs,
	})
}
