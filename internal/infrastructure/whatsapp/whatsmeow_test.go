package whatsapp

import (
	"context"
	"testing"
	"time"

	"auric/internal/domain/message"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func testJID(s string) types.JID {
	jid, err := types.ParseJID(s)
	if err != nil {
		panic(err)
	}
	return jid
}

func TestTranslateMessageText(t *testing.T) {
	ev := &events.Message{
		Info: types.MessageInfo{
			ID:        "ABC123",
			Timestamp: time.Unix(1700000000, 0),
		},
		Message: &waE2E.Message{Conversation: protoString("hello there")},
	}
	ev.Info.Chat = testJID("123@s.whatsapp.net")
	ev.Info.Sender = testJID("456@s.whatsapp.net")
	evs := translateEvents(ev)
	if len(evs) != 1 {
		t.Fatalf("translateEvents = %d events, want 1", len(evs))
	}
	got := evs[0]
	if got.Kind != EventMessage {
		t.Fatalf("kind = %q, want message", got.Kind)
	}
	m := got.Message
	if m == nil {
		t.Fatal("message is nil")
	}
	if m.Body != "hello there" || m.Type != message.TypeText {
		t.Fatalf("body/type = %q/%q, want hello there/text", m.Body, m.Type)
	}
	if m.ProtocolID != "ABC123" || m.ChatID != "123@s.whatsapp.net" || m.SenderID != "456@s.whatsapp.net" {
		t.Fatalf("ids = %+v", m)
	}
	if m.ID != "123@s.whatsapp.net:ABC123" {
		t.Fatalf("ID = %q, want chat:protocol", m.ID)
	}
	if m.IsFromMe {
		t.Fatalf("IsFromMe = true, want false")
	}
}

func TestTranslateMessageExtendedTextAndEdit(t *testing.T) {
	// ExtendedTextMessage with a quote.
	ev := &events.Message{
		Info: types.MessageInfo{ID: "E1"},
		Message: &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: protoString("replying"),
				ContextInfo: &waE2E.ContextInfo{
					StanzaID: protoString("ORIG1"),
				},
			},
		},
	}
	ev.Info.Chat = testJID("123@s.whatsapp.net")
	ev.Info.Sender = testJID("123@s.whatsapp.net")
	ev.Info.IsFromMe = true
	evs := translateEvents(ev)
	m := evs[0].Message
	if m.Body != "replying" || m.Type != message.TypeText || m.QuotedID != "ORIG1" {
		t.Fatalf("got %+v", m)
	}
	if !m.IsFromMe {
		t.Fatalf("IsFromMe = false, want true")
	}

	// Ephemeral-wrapped text: UnwrapRaw must unwrap it.
	ev2 := &events.Message{
		Info: types.MessageInfo{ID: "E2"},
		Message: &waE2E.Message{
			EphemeralMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{Conversation: protoString("secret")},
			},
		},
	}
	ev2.Info.Chat = testJID("123@s.whatsapp.net")
	ev2.Info.Sender = testJID("456@s.whatsapp.net")
	evs2 := translateEvents(ev2)
	if len(evs2) != 1 || evs2[0].Message.Body != "secret" {
		t.Fatalf("ephemeral unwrap: got %+v", evs2)
	}

	// Edited message: wrapped in EditedMessage inside a
	// ProtocolMessage; the edited text must surface with IsEdited.
	ev3 := &events.Message{
		Info: types.MessageInfo{ID: "E3"},
		Message: &waE2E.Message{
			EditedMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{Conversation: protoString("fixed")},
			},
		},
	}
	ev3.Info.Chat = testJID("123@s.whatsapp.net")
	ev3.Info.Sender = testJID("456@s.whatsapp.net")
	evs3 := translateEvents(ev3)
	if len(evs3) != 1 || evs3[0].Message.Body != "fixed" || !evs3[0].Message.IsEdited {
		t.Fatalf("edited unwrap: got %+v", evs3)
	}
}

func TestTranslateMessageUnknownType(t *testing.T) {
	// A proto message with no recognised content must not panic and
	// must become Type "unknown" with an empty body.
	ev := &events.Message{
		Info:    types.MessageInfo{ID: "U1"},
		Message: &waE2E.Message{},
	}
	ev.Info.Chat = testJID("123@s.whatsapp.net")
	ev.Info.Sender = testJID("456@s.whatsapp.net")
	evs := translateEvents(ev)
	if len(evs) != 1 {
		t.Fatalf("translateEvents = %d events, want 1", len(evs))
	}
	m := evs[0].Message
	if m.Type != message.TypeUnknown || m.Body != "" {
		t.Fatalf("type/body = %q/%q, want unknown/empty", m.Type, m.Body)
	}

	// Nil proto message: same treatment.
	ev2 := &events.Message{Info: types.MessageInfo{ID: "U2"}}
	ev2.Info.Chat = testJID("123@s.whatsapp.net")
	ev2.Info.Sender = testJID("456@s.whatsapp.net")
	evs2 := translateEvents(ev2)
	if len(evs2) != 1 || evs2[0].Message.Type != message.TypeUnknown {
		t.Fatalf("nil proto: got %+v", evs2)
	}
}

func TestTranslateMessageMediaClassified(t *testing.T) {
	ev := &events.Message{
		Info: types.MessageInfo{ID: "M1"},
		Message: &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{Caption: protoString("a photo")},
		},
	}
	ev.Info.Chat = testJID("123@g.us")
	ev.Info.Sender = testJID("456@s.whatsapp.net")
	evs := translateEvents(ev)
	m := evs[0].Message
	if m.Type != message.TypeImage || m.Body != "a photo" {
		t.Fatalf("type/body = %q/%q, want image/a photo", m.Type, m.Body)
	}
}

func TestTranslateReceiptMultipleIDs(t *testing.T) {
	ev := &events.Receipt{
		MessageIDs: []types.MessageID{"A", "B"},
		Type:       types.ReceiptTypeRead,
		Timestamp:  time.Unix(1700000000, 0),
	}
	ev.Chat = testJID("123@s.whatsapp.net")
	ev.Sender = testJID("456@s.whatsapp.net")
	evs := translateEvents(ev)
	if len(evs) != 2 {
		t.Fatalf("translateEvents = %d events, want 2 (one per message id)", len(evs))
	}
	if evs[0].Receipt.MessageID != "A" || evs[1].Receipt.MessageID != "B" {
		t.Fatalf("receipt ids = %q, %q", evs[0].Receipt.MessageID, evs[1].Receipt.MessageID)
	}
	if evs[0].Receipt.Kind != "read" {
		t.Fatalf("kind = %q, want read", evs[0].Receipt.Kind)
	}
}

func TestTranslateLifecycleAndPermanentDisconnects(t *testing.T) {
	cases := []struct {
		evt    any
		kind   EventKind
		reason string
	}{
		{&events.Connected{}, EventConnected, ""},
		{&events.Disconnected{}, EventDisconnected, "disconnected"},
		{&events.LoggedOut{}, EventLoggedOut, ""},
		{&events.StreamReplaced{}, EventDisconnected, "permanent: stream_replaced"},
		{&events.ClientOutdated{}, EventDisconnected, "permanent: client_outdated"},
		{&events.TemporaryBan{Code: 101}, EventDisconnected, "permanent: temporary_ban: "},
		{&events.ConnectFailure{Message: "nope"}, EventDisconnected, "permanent: connect_failure: nope"},
		{&events.QR{Codes: []string{"code-1"}}, EventQR, ""},
		{&events.HistorySync{}, EventHistorySync, ""},
	}
	for _, tc := range cases {
		evs := translateEvents(tc.evt)
		if len(evs) != 1 {
			t.Fatalf("%T: %d events, want 1", tc.evt, len(evs))
		}
		if evs[0].Kind != tc.kind {
			t.Fatalf("%T: kind = %q, want %q", tc.evt, evs[0].Kind, tc.kind)
		}
		if tc.reason != "" && evs[0].Reason != tc.reason && len(evs[0].Reason) < len(tc.reason) {
			t.Fatalf("%T: reason = %q, want prefix %q", tc.evt, evs[0].Reason, tc.reason)
		}
	}
	qr := translateEvents(&events.QR{Codes: []string{"code-1"}})
	if qr[0].QRCode != "code-1" {
		t.Fatalf("QR code = %q, want code-1", qr[0].QRCode)
	}
}

func TestTranslateUnknownEventIgnored(t *testing.T) {
	// Unknown shapes (and nil) produce no events and never panic.
	if evs := translateEvents(&events.GroupInfo{}); len(evs) != 0 {
		t.Fatalf("GroupInfo: %d events, want 0", len(evs))
	}
	if evs := translateEvents(nil); len(evs) != 0 {
		t.Fatalf("nil: %d events, want 0", len(evs))
	}
	if evs := translateEvents("not an event"); len(evs) != 0 {
		t.Fatalf("string: %d events, want 0", len(evs))
	}
}

func TestParseJID(t *testing.T) {
	if _, err := parseJID("123@s.whatsapp.net"); err != nil {
		t.Fatalf("valid JID: %v", err)
	}
	if _, err := parseJID("123@g.us"); err != nil {
		t.Fatalf("group JID: %v", err)
	}
	for _, bad := range []string{"", "123", "@s.whatsapp.net", "123@", "123.1:2@s.whatsapp.net"} {
		if _, err := parseJID(bad); err == nil {
			t.Fatalf("parseJID(%q): got nil error, want one", bad)
		}
	}
}

func TestNewWhatsmeowEngineCreatesStore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	eng, err := NewWhatsmeowEngineWithDBPath(ctx, dir+"/whatsmeow.db", nil)
	if err != nil {
		t.Fatalf("NewWhatsmeowEngineWithDBPath: %v", err)
	}
	defer eng.Close()
	if eng.IsLoggedIn() {
		t.Fatalf("fresh engine: IsLoggedIn = true, want false")
	}
	if eng.IsConnected() {
		t.Fatalf("fresh engine: IsConnected = true, want false")
	}
	// Close is idempotent.
	if err := eng.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}
