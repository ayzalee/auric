package messaging

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"auric/internal/domain/message"
	"auric/internal/infrastructure/database"
	"auric/internal/infrastructure/whatsapp"
)

// fakeEngine is a test-only whatsapp.Engine. It lives in this _test.go
// file only — there is no fake in non-test code.
type fakeEngine struct {
	sendErr error
	sent    []sentCall
	marked  []markCall
	closed  bool
}

type sentCall struct {
	to  string
	msg message.Message
}

type markCall struct {
	chatID string
	ids    []string
}

func (f *fakeEngine) Connect(ctx context.Context) error { return nil }
func (f *fakeEngine) Disconnect() error                 { return nil }
func (f *fakeEngine) IsConnected() bool                 { return true }
func (f *fakeEngine) IsLoggedIn() bool                  { return true }
func (f *fakeEngine) QRChannel(ctx context.Context) (<-chan string, error) {
	ch := make(chan string)
	close(ch)
	return ch, nil
}
func (f *fakeEngine) PairWithCode(ctx context.Context, phone string) (string, error) {
	return "1234-5678", nil
}
func (f *fakeEngine) Logout(ctx context.Context) error { return nil }
func (f *fakeEngine) SendMessage(ctx context.Context, to string, msg message.Message) (whatsapp.SentMessage, error) {
	if f.sendErr != nil {
		return whatsapp.SentMessage{}, f.sendErr
	}
	f.sent = append(f.sent, sentCall{to: to, msg: msg})
	return whatsapp.SentMessage{ProtocolID: "3EB0TEST", ChatID: to, Timestamp: time.Unix(1700000000, 0)}, nil
}
func (f *fakeEngine) MarkRead(ctx context.Context, chatID string, ids []string) error {
	f.marked = append(f.marked, markCall{chatID: chatID, ids: ids})
	return nil
}
func (f *fakeEngine) SendPresence(ctx context.Context, available bool) error          { return nil }
func (f *fakeEngine) AddHandler(fn func(ctx context.Context, ev whatsapp.Event) bool) {}
func (f *fakeEngine) Close() error {
	f.closed = true
	return nil
}

func openTestStore(t *testing.T) *database.Store {
	t.Helper()
	ctx := context.Background()
	store, err := database.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return store
}

func newTestService(t *testing.T) (*Service, *fakeEngine, *database.Store) {
	t.Helper()
	eng := &fakeEngine{}
	store := openTestStore(t)
	return New(eng, store, slog.Default()), eng, store
}

func TestSendTextPersistsOutbound(t *testing.T) {
	ctx := context.Background()
	svc, eng, store := newTestService(t)
	out, err := svc.SendText(ctx, "123@s.whatsapp.net", "hello")
	if err != nil {
		t.Fatalf("SendText: %v", err)
	}
	if out.ProtocolID != "3EB0TEST" || out.ChatID != "123@s.whatsapp.net" || out.Body != "hello" || !out.IsFromMe {
		t.Fatalf("sent message = %+v", out)
	}
	if len(eng.sent) != 1 || eng.sent[0].to != "123@s.whatsapp.net" {
		t.Fatalf("engine sent = %+v", eng.sent)
	}
	msgs, err := store.ListMessages(ctx, "123@s.whatsapp.net", 10, 0)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ProtocolID != "3EB0TEST" || msgs[0].Body != "hello" {
		t.Fatalf("stored messages = %+v", msgs)
	}
	// And through the service's own ListMessages.
	listed, err := svc.ListMessages(ctx, "123@s.whatsapp.net", 10, 0)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListMessages = %v, err %v", listed, err)
	}
}

func TestSendTextValidation(t *testing.T) {
	ctx := context.Background()
	svc, eng, _ := newTestService(t)
	for _, tc := range []struct{ to, body string }{
		{"123@s.whatsapp.net", ""},
		{"123@s.whatsapp.net", "   "},
		{"", "hello"},
		{"123", "hello"},
		{"@s.whatsapp.net", "hello"},
		{"123@", "hello"},
		{"123 @s.whatsapp.net", "hello"},
	} {
		if _, err := svc.SendText(ctx, tc.to, tc.body); err == nil {
			t.Fatalf("SendText(%q, %q): got nil error, want one", tc.to, tc.body)
		}
	}
	if len(eng.sent) != 0 {
		t.Fatalf("engine sent %d messages for invalid input, want 0", len(eng.sent))
	}
}

func TestSendTextEngineErrorNotPersisted(t *testing.T) {
	ctx := context.Background()
	svc, eng, store := newTestService(t)
	eng.sendErr = errors.New("not connected")
	if _, err := svc.SendText(ctx, "123@s.whatsapp.net", "hello"); err == nil {
		t.Fatal("SendText with failing engine: got nil error, want one")
	}
	msgs, err := store.ListMessages(ctx, "123@s.whatsapp.net", 10, 0)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("stored %d messages after failed send, want 0", len(msgs))
	}
}

func TestHandleEventPersistsMessageAndDedups(t *testing.T) {
	ctx := context.Background()
	svc, _, store := newTestService(t)
	ev := whatsapp.Event{
		Kind:   whatsapp.EventMessage,
		ChatID: "123@s.whatsapp.net",
		Message: &message.Message{
			ProtocolID: "ABC",
			ChatID:     "123@s.whatsapp.net",
			SenderID:   "456@s.whatsapp.net",
			Type:       message.TypeText,
			Body:       "hi",
			Timestamp:  time.Unix(1700000000, 0),
		},
		At: time.Now(),
	}
	if err := svc.HandleEvent(ctx, ev); err != nil {
		t.Fatalf("HandleEvent: %v", err)
	}
	// Redelivery of the same message is a no-op, not an error.
	if err := svc.HandleEvent(ctx, ev); err != nil {
		t.Fatalf("HandleEvent redelivery: %v", err)
	}
	msgs, err := store.ListMessages(ctx, "123@s.whatsapp.net", 10, 0)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Body != "hi" {
		t.Fatalf("stored messages = %+v, want exactly one 'hi'", msgs)
	}
}

func TestHandleEventReceipt(t *testing.T) {
	ctx := context.Background()
	svc, _, store := newTestService(t)
	// Store the message first so the receipt has a target.
	if _, err := svc.SendText(ctx, "123@s.whatsapp.net", "hello"); err != nil {
		t.Fatalf("SendText: %v", err)
	}
	ev := whatsapp.Event{
		Kind:   whatsapp.EventReceipt,
		ChatID: "123@s.whatsapp.net",
		Receipt: &message.Receipt{
			MessageID: "3EB0TEST",
			ChatID:    "123@s.whatsapp.net",
			SenderID:  "123@s.whatsapp.net",
			Kind:      "read",
			Timestamp: time.Now(),
		},
		At: time.Now(),
	}
	if err := svc.HandleEvent(ctx, ev); err != nil {
		t.Fatalf("HandleEvent receipt: %v", err)
	}
	receipts, err := store.ListReceipts(ctx, "3EB0TEST")
	if err != nil {
		t.Fatalf("ListReceipts: %v", err)
	}
	if len(receipts) != 1 || receipts[0].Kind != "read" {
		t.Fatalf("receipts = %+v, want one read receipt", receipts)
	}
}

func TestHandleEventMissingPayloadErrors(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newTestService(t)
	if err := svc.HandleEvent(ctx, whatsapp.Event{Kind: whatsapp.EventMessage}); err == nil {
		t.Fatal("message event without a message: got nil error, want one")
	}
	if err := svc.HandleEvent(ctx, whatsapp.Event{Kind: whatsapp.EventReceipt}); err == nil {
		t.Fatal("receipt event without a receipt: got nil error, want one")
	}
}

func TestHandleEventStoreFailureReturnsError(t *testing.T) {
	// The adapter must NOT ACK when persistence fails: HandleEvent
	// returns the error so the caller withholds the ACK.
	ctx := context.Background()
	store := openTestStore(t)
	eng := &fakeEngine{}
	svc := New(eng, store, slog.Default())
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	ev := whatsapp.Event{
		Kind:   whatsapp.EventMessage,
		ChatID: "123@s.whatsapp.net",
		Message: &message.Message{
			ProtocolID: "ABC",
			ChatID:     "123@s.whatsapp.net",
			SenderID:   "456@s.whatsapp.net",
			Type:       message.TypeText,
			Body:       "hi",
		},
	}
	if err := svc.HandleEvent(ctx, ev); err == nil {
		t.Fatal("HandleEvent with closed store: got nil error, want one")
	}
	// Other event kinds do not touch the store and still return nil.
	if err := svc.HandleEvent(ctx, whatsapp.Event{Kind: whatsapp.EventConnected}); err != nil {
		t.Fatalf("connected event with closed store: %v", err)
	}
}

func TestMarkReadDelegates(t *testing.T) {
	ctx := context.Background()
	svc, eng, _ := newTestService(t)
	if err := svc.MarkRead(ctx, "123@s.whatsapp.net", []string{"A", "B"}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if len(eng.marked) != 1 || len(eng.marked[0].ids) != 2 {
		t.Fatalf("engine marked = %+v", eng.marked)
	}
	if err := svc.MarkRead(ctx, "123@s.whatsapp.net", nil); err == nil {
		t.Fatal("MarkRead with no ids: got nil error, want one")
	}
	if err := svc.MarkRead(ctx, "not-a-jid", []string{"A"}); err == nil {
		t.Fatal("MarkRead with bad JID: got nil error, want one")
	}
}
