package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"auric/internal/domain/contact"
	"auric/internal/domain/group"
	"auric/internal/domain/media"
	"auric/internal/domain/message"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return store
}

func TestMigrationsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	for i := 0; i < 2; i++ {
		if err := store.Migrate(ctx); err != nil {
			t.Fatalf("Migrate #%d: %v", i+1, err)
		}
	}
	// Tables exist and are usable after the second apply.
	if err := store.SetSetting(ctx, "k", "v"); err != nil {
		t.Fatalf("SetSetting after double migrate: %v", err)
	}
	// schema_migrations has exactly one row for version 1.
	var count int
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 1`).Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if count != 1 {
		t.Fatalf("schema_migrations rows for v1 = %d, want 1", count)
	}
}

func TestSaveMessageDedup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	m := message.Message{
		ProtocolID: "proto-1", ChatID: "123@s.whatsapp.net", SenderID: "123@s.whatsapp.net",
		Type: message.TypeText, Body: "hello", Timestamp: time.Now().UTC(),
	}
	if err := store.SaveMessage(ctx, m); err != nil {
		t.Fatalf("SaveMessage: %v", err)
	}
	// Second insert of the same chat + protocol id must not duplicate.
	if err := store.SaveMessage(ctx, m); err != nil {
		t.Fatalf("SaveMessage duplicate: %v", err)
	}
	got, err := store.ListMessages(ctx, m.ChatID, 10, 0)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("ListMessages = %d messages, want 1", len(got))
	}
	if got[0].Body != "hello" {
		t.Fatalf("body = %q, want hello", got[0].Body)
	}
	// Same protocol id in a different chat is a different message.
	m2 := m
	m2.ChatID = "456@s.whatsapp.net"
	if err := store.SaveMessage(ctx, m2); err != nil {
		t.Fatalf("SaveMessage other chat: %v", err)
	}
	got, err = store.ListMessages(ctx, m2.ChatID, 10, 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("ListMessages other chat = %d, err %v, want 1", len(got), err)
	}
}

func TestListMessagesPagination(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	chatID := "123@s.whatsapp.net"
	base := time.Now().UTC().Add(-time.Hour)
	for i := 0; i < 5; i++ {
		m := message.Message{
			ProtocolID: "p" + string(rune('0'+i)), ChatID: chatID, SenderID: "a@s.whatsapp.net",
			Type: message.TypeText, Body: "msg", Timestamp: base.Add(time.Duration(i) * time.Minute),
		}
		// Use distinct protocol ids without rune tricks above being ambiguous.
		m.ProtocolID = "proto-" + string(rune('a'+i))
		if err := store.SaveMessage(ctx, m); err != nil {
			t.Fatalf("SaveMessage %d: %v", i, err)
		}
	}
	page1, err := store.ListMessages(ctx, chatID, 2, 0)
	if err != nil {
		t.Fatalf("ListMessages page1: %v", err)
	}
	if len(page1) != 2 || page1[0].ProtocolID != "proto-a" || page1[1].ProtocolID != "proto-b" {
		t.Fatalf("page1 = %v, want proto-a, proto-b", protocolIDs(page1))
	}
	page2, err := store.ListMessages(ctx, chatID, 2, 2)
	if err != nil {
		t.Fatalf("ListMessages page2: %v", err)
	}
	if len(page2) != 2 || page2[0].ProtocolID != "proto-c" || page2[1].ProtocolID != "proto-d" {
		t.Fatalf("page2 = %v, want proto-c, proto-d", protocolIDs(page2))
	}
	page3, err := store.ListMessages(ctx, chatID, 2, 4)
	if err != nil {
		t.Fatalf("ListMessages page3: %v", err)
	}
	if len(page3) != 1 || page3[0].ProtocolID != "proto-e" {
		t.Fatalf("page3 = %v, want proto-e", protocolIDs(page3))
	}
	empty, err := store.ListMessages(ctx, chatID, 2, 10)
	if err != nil || len(empty) != 0 {
		t.Fatalf("ListMessages beyond end = %d, err %v, want 0", len(empty), err)
	}
}

func protocolIDs(ms []message.Message) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.ProtocolID
	}
	return out
}

func TestContactChatGroupReceiptMediaSettings(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	c := contact.Contact{JID: "123@s.whatsapp.net", PushName: "Alice", FullName: "Alice A", IsBusiness: true}
	if err := store.SaveContact(ctx, c); err != nil {
		t.Fatalf("SaveContact: %v", err)
	}
	gotC, err := store.GetContact(ctx, c.JID)
	if err != nil || gotC.PushName != "Alice" || !gotC.IsBusiness {
		t.Fatalf("GetContact = %+v, err %v", gotC, err)
	}
	contacts, err := store.ListContacts(ctx, 10, 0)
	if err != nil || len(contacts) != 1 {
		t.Fatalf("ListContacts = %d, err %v, want 1", len(contacts), err)
	}

	ch := Chat{ID: "chat-1", JID: "123@s.whatsapp.net", Type: "dm", Name: "Alice"}
	if err := store.SaveChat(ctx, ch); err != nil {
		t.Fatalf("SaveChat: %v", err)
	}
	chats, err := store.ListChats(ctx, 10, 0)
	if err != nil || len(chats) != 1 || chats[0].Name != "Alice" {
		t.Fatalf("ListChats = %+v, err %v", chats, err)
	}

	g := group.Group{JID: "123@g.us", Name: "Team", Participants: []string{"a@s.whatsapp.net", "b@s.whatsapp.net"}}
	if err := store.SaveGroup(ctx, g); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}
	gotG, err := store.GetGroup(ctx, g.JID)
	if err != nil || gotG.Name != "Team" || len(gotG.Participants) != 2 {
		t.Fatalf("GetGroup = %+v, err %v", gotG, err)
	}

	m := message.Message{ProtocolID: "p1", ChatID: "123@s.whatsapp.net", Type: message.TypeText, Body: "hi", Timestamp: time.Now().UTC()}
	if err := store.SaveMessage(ctx, m); err != nil {
		t.Fatalf("SaveMessage: %v", err)
	}
	saved, err := store.GetMessageByProtocolID(ctx, m.ChatID, "p1")
	if err != nil {
		t.Fatalf("GetMessageByProtocolID: %v", err)
	}
	r := message.Receipt{MessageID: saved.ID, ChatID: m.ChatID, SenderID: "123@s.whatsapp.net", Kind: "read", Timestamp: time.Now().UTC()}
	if err := store.SaveReceipt(ctx, r); err != nil {
		t.Fatalf("SaveReceipt: %v", err)
	}
	if err := store.SaveReceipt(ctx, r); err != nil {
		t.Fatalf("SaveReceipt duplicate: %v", err)
	}
	receipts, err := store.ListReceipts(ctx, saved.ID)
	if err != nil || len(receipts) != 1 {
		t.Fatalf("ListReceipts = %d, err %v, want 1", len(receipts), err)
	}

	md := media.Media{ID: "media-1", MessageID: saved.ID, Kind: "image", MIMEType: "image/jpeg", Size: 42, FileSHA256: []byte{1, 2, 3}}
	if err := store.SaveMedia(ctx, md); err != nil {
		t.Fatalf("SaveMedia: %v", err)
	}
	gotM, err := store.GetMedia(ctx, "media-1")
	if err != nil || gotM.Size != 42 {
		t.Fatalf("GetMedia = %+v, err %v", gotM, err)
	}

	if err := store.SetSetting(ctx, "theme", "dark"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	v, err := store.GetSetting(ctx, "theme")
	if err != nil || v != "dark" {
		t.Fatalf("GetSetting = %q, err %v, want dark", v, err)
	}
	if _, err := store.GetSetting(ctx, "missing"); err == nil {
		t.Error("GetSetting missing = nil error, want error")
	}
	if _, err := store.GetMessage(ctx, "missing"); err == nil {
		t.Error("GetMessage missing = nil error, want error")
	}
}
