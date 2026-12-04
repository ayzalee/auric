package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"auric/internal/domain/contact"
	"auric/internal/domain/group"
	"auric/internal/domain/media"
	"auric/internal/domain/message"
)

// normalizeLimitOffset applies sane bounds for paginated lists.
func normalizeLimitOffset(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// --- messages ---

// SaveMessage inserts a message, deduplicating on (chat_id, protocol_id).
// A second insert of the same chat + protocol id is a no-op: it returns
// nil and does not duplicate the row. The message ID defaults to
// "chatID:protocolID" when empty.
func (s *Store) SaveMessage(ctx context.Context, m message.Message) error {
	_, err := s.saveMessage(ctx, s.db, m)
	return err
}

func (s *Store) saveMessage(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, m message.Message) (bool, error) {
	if strings.TrimSpace(m.ChatID) == "" || strings.TrimSpace(m.ProtocolID) == "" {
		return false, fmt.Errorf("database: SaveMessage requires ChatID and ProtocolID")
	}
	if m.ID == "" {
		m.ID = m.ChatID + ":" + m.ProtocolID
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	if m.Timestamp.IsZero() {
		m.Timestamp = m.CreatedAt
	}
	res, err := db.ExecContext(ctx, `INSERT INTO messages
		(id, protocol_id, chat_id, sender_id, is_from_me, type, body, quoted_id, timestamp, is_edited, is_revoked, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(chat_id, protocol_id) DO NOTHING`,
		m.ID, m.ProtocolID, m.ChatID, m.SenderID, boolToInt(m.IsFromMe), string(m.Type),
		m.Body, m.QuotedID, m.Timestamp.UTC().Format(time.RFC3339Nano),
		boolToInt(m.IsEdited), boolToInt(m.IsRevoked), m.CreatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return false, fmt.Errorf("database: SaveMessage %s: %w", m.ID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("database: SaveMessage %s rows affected: %w", m.ID, err)
	}
	return n > 0, nil
}

// SaveMessageWithReceipts persists a message and its receipts in ONE
// transaction, so the processor's persist-then-ACK path is atomic: the
// adapter ACKs only after this returns nil.
func (s *Store) SaveMessageWithReceipts(ctx context.Context, m message.Message, receipts []message.Receipt) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("database: SaveMessageWithReceipts begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := s.saveMessage(ctx, tx, m); err != nil {
		return err
	}
	for _, r := range receipts {
		if _, err := s.saveReceipt(ctx, tx, r); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("database: SaveMessageWithReceipts commit: %w", err)
	}
	return nil
}

// GetMessage returns a message by its app ID.
func (s *Store) GetMessage(ctx context.Context, id string) (message.Message, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, protocol_id, chat_id, sender_id, is_from_me, type, body, quoted_id, timestamp, is_edited, is_revoked, created_at
		FROM messages WHERE id = ?`, id)
	return scanMessage(row)
}

// GetMessageByProtocolID returns a message by chat + protocol id.
func (s *Store) GetMessageByProtocolID(ctx context.Context, chatID, protocolID string) (message.Message, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, protocol_id, chat_id, sender_id, is_from_me, type, body, quoted_id, timestamp, is_edited, is_revoked, created_at
		FROM messages WHERE chat_id = ? AND protocol_id = ?`, chatID, protocolID)
	return scanMessage(row)
}

type messageRow interface{ Scan(...any) error }

func scanMessage(row messageRow) (message.Message, error) {
	var m message.Message
	var typ, ts, created string
	var isFromMe, isEdited, isRevoked int
	err := row.Scan(&m.ID, &m.ProtocolID, &m.ChatID, &m.SenderID, &isFromMe, &typ, &m.Body,
		&m.QuotedID, &ts, &isEdited, &isRevoked, &created)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return message.Message{}, fmt.Errorf("database: GetMessage: %w", err)
		}
		return message.Message{}, fmt.Errorf("database: GetMessage scan: %w", err)
	}
	m.Type = message.Type(typ)
	m.IsFromMe = isFromMe != 0
	m.IsEdited = isEdited != 0
	m.IsRevoked = isRevoked != 0
	m.Timestamp = parseTime(ts)
	m.CreatedAt = parseTime(created)
	return m, nil
}

// ListMessages returns messages for a chat in chronological order
// (oldest first), paginated by limit/offset.
func (s *Store) ListMessages(ctx context.Context, chatID string, limit, offset int) ([]message.Message, error) {
	limit, offset = normalizeLimitOffset(limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT id, protocol_id, chat_id, sender_id, is_from_me, type, body, quoted_id, timestamp, is_edited, is_revoked, created_at
		FROM messages WHERE chat_id = ? ORDER BY timestamp ASC, id ASC LIMIT ? OFFSET ?`, chatID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("database: ListMessages: %w", err)
	}
	defer rows.Close()
	out := []message.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListMessages rows: %w", err)
	}
	return out, nil
}

// --- contacts ---

// SaveContact inserts or updates a contact by JID.
func (s *Store) SaveContact(ctx context.Context, c contact.Contact) error {
	if strings.TrimSpace(c.JID) == "" {
		return fmt.Errorf("database: SaveContact requires JID")
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO contacts (jid, lid, push_name, full_name, short_name, is_business, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET lid=excluded.lid, push_name=excluded.push_name, full_name=excluded.full_name,
			short_name=excluded.short_name, is_business=excluded.is_business, updated_at=excluded.updated_at`,
		c.JID, c.LID, c.PushName, c.FullName, c.ShortName, boolToInt(c.IsBusiness), c.UpdatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("database: SaveContact %s: %w", c.JID, err)
	}
	return nil
}

// GetContact returns a contact by JID.
func (s *Store) GetContact(ctx context.Context, jid string) (contact.Contact, error) {
	var c contact.Contact
	var isBusiness int
	var updated string
	err := s.db.QueryRowContext(ctx, `SELECT jid, lid, push_name, full_name, short_name, is_business, updated_at
		FROM contacts WHERE jid = ?`, jid).Scan(&c.JID, &c.LID, &c.PushName, &c.FullName, &c.ShortName, &isBusiness, &updated)
	if err != nil {
		return contact.Contact{}, fmt.Errorf("database: GetContact %s: %w", jid, err)
	}
	c.IsBusiness = isBusiness != 0
	c.UpdatedAt = parseTime(updated)
	return c, nil
}

// ListContacts returns contacts ordered by JID, paginated.
func (s *Store) ListContacts(ctx context.Context, limit, offset int) ([]contact.Contact, error) {
	limit, offset = normalizeLimitOffset(limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT jid, lid, push_name, full_name, short_name, is_business, updated_at
		FROM contacts ORDER BY jid ASC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("database: ListContacts: %w", err)
	}
	defer rows.Close()
	out := []contact.Contact{}
	for rows.Next() {
		var c contact.Contact
		var isBusiness int
		var updated string
		if err := rows.Scan(&c.JID, &c.LID, &c.PushName, &c.FullName, &c.ShortName, &isBusiness, &updated); err != nil {
			return nil, fmt.Errorf("database: ListContacts scan: %w", err)
		}
		c.IsBusiness = isBusiness != 0
		c.UpdatedAt = parseTime(updated)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListContacts rows: %w", err)
	}
	return out, nil
}

// --- chats ---

// SaveChat inserts or updates a chat by ID.
func (s *Store) SaveChat(ctx context.Context, ch Chat) error {
	if strings.TrimSpace(ch.ID) == "" || strings.TrimSpace(ch.JID) == "" {
		return fmt.Errorf("database: SaveChat requires ID and JID")
	}
	if ch.CreatedAt.IsZero() {
		ch.CreatedAt = time.Now().UTC()
	}
	if ch.UpdatedAt.IsZero() {
		ch.UpdatedAt = ch.CreatedAt
	}
	if ch.Type == "" {
		ch.Type = "dm"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO chats (id, jid, type, name, last_message_id, unread_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET jid=excluded.jid, type=excluded.type, name=excluded.name,
			last_message_id=excluded.last_message_id, unread_count=excluded.unread_count, updated_at=excluded.updated_at`,
		ch.ID, ch.JID, ch.Type, ch.Name, ch.LastMessageID, ch.UnreadCount,
		ch.CreatedAt.UTC().Format(time.RFC3339Nano), ch.UpdatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("database: SaveChat %s: %w", ch.ID, err)
	}
	return nil
}

// GetChat returns a chat by ID.
func (s *Store) GetChat(ctx context.Context, id string) (Chat, error) {
	var ch Chat
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id, jid, type, name, last_message_id, unread_count, created_at, updated_at
		FROM chats WHERE id = ?`, id).Scan(&ch.ID, &ch.JID, &ch.Type, &ch.Name, &ch.LastMessageID, &ch.UnreadCount, &created, &updated)
	if err != nil {
		return Chat{}, fmt.Errorf("database: GetChat %s: %w", id, err)
	}
	ch.CreatedAt = parseTime(created)
	ch.UpdatedAt = parseTime(updated)
	return ch, nil
}

// ListChats returns chats ordered by most recently updated first.
func (s *Store) ListChats(ctx context.Context, limit, offset int) ([]Chat, error) {
	limit, offset = normalizeLimitOffset(limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT id, jid, type, name, last_message_id, unread_count, created_at, updated_at
		FROM chats ORDER BY updated_at DESC, id ASC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("database: ListChats: %w", err)
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		var ch Chat
		var created, updated string
		if err := rows.Scan(&ch.ID, &ch.JID, &ch.Type, &ch.Name, &ch.LastMessageID, &ch.UnreadCount, &created, &updated); err != nil {
			return nil, fmt.Errorf("database: ListChats scan: %w", err)
		}
		ch.CreatedAt = parseTime(created)
		ch.UpdatedAt = parseTime(updated)
		out = append(out, ch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListChats rows: %w", err)
	}
	return out, nil
}

// --- groups ---

// SaveGroup inserts or updates a group and replaces its participant
// list, in one transaction.
func (s *Store) SaveGroup(ctx context.Context, g group.Group) error {
	if strings.TrimSpace(g.JID) == "" {
		return fmt.Errorf("database: SaveGroup requires JID")
	}
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC()
	}
	if g.UpdatedAt.IsZero() {
		g.UpdatedAt = g.CreatedAt
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("database: SaveGroup begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO groups (jid, name, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET name=excluded.name, description=excluded.description, updated_at=excluded.updated_at`,
		g.JID, g.Name, g.Description, g.CreatedAt.UTC().Format(time.RFC3339Nano), g.UpdatedAt.UTC().Format(time.RFC3339Nano)); err != nil {
		return fmt.Errorf("database: SaveGroup %s: %w", g.JID, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM group_participants WHERE group_jid = ?`, g.JID); err != nil {
		return fmt.Errorf("database: SaveGroup %s clear participants: %w", g.JID, err)
	}
	for _, p := range g.Participants {
		if _, err := tx.ExecContext(ctx, `INSERT INTO group_participants (group_jid, participant_jid) VALUES (?, ?)`, g.JID, p); err != nil {
			return fmt.Errorf("database: SaveGroup %s participant %s: %w", g.JID, p, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("database: SaveGroup %s commit: %w", g.JID, err)
	}
	return nil
}

// GetGroup returns a group with its participants.
func (s *Store) GetGroup(ctx context.Context, jid string) (group.Group, error) {
	var g group.Group
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT jid, name, description, created_at, updated_at FROM groups WHERE jid = ?`, jid).
		Scan(&g.JID, &g.Name, &g.Description, &created, &updated)
	if err != nil {
		return group.Group{}, fmt.Errorf("database: GetGroup %s: %w", jid, err)
	}
	g.CreatedAt = parseTime(created)
	g.UpdatedAt = parseTime(updated)
	participants, err := s.listGroupParticipants(ctx, jid)
	if err != nil {
		return group.Group{}, err
	}
	g.Participants = participants
	return g, nil
}

func (s *Store) listGroupParticipants(ctx context.Context, groupJID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT participant_jid FROM group_participants WHERE group_jid = ? ORDER BY participant_jid ASC`, groupJID)
	if err != nil {
		return nil, fmt.Errorf("database: list group participants: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("database: list group participants scan: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: list group participants rows: %w", err)
	}
	return out, nil
}

// ListGroups returns groups ordered by JID, paginated.
func (s *Store) ListGroups(ctx context.Context, limit, offset int) ([]group.Group, error) {
	limit, offset = normalizeLimitOffset(limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT jid, name, description, created_at, updated_at FROM groups ORDER BY jid ASC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("database: ListGroups: %w", err)
	}
	defer rows.Close()
	out := []group.Group{}
	for rows.Next() {
		var g group.Group
		var created, updated string
		if err := rows.Scan(&g.JID, &g.Name, &g.Description, &created, &updated); err != nil {
			return nil, fmt.Errorf("database: ListGroups scan: %w", err)
		}
		g.CreatedAt = parseTime(created)
		g.UpdatedAt = parseTime(updated)
		participants, err := s.listGroupParticipants(ctx, g.JID)
		if err != nil {
			return nil, err
		}
		g.Participants = participants
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListGroups rows: %w", err)
	}
	return out, nil
}

// --- receipts ---

// SaveReceipt inserts a receipt, deduplicating on (message_id, sender_id, kind).
func (s *Store) SaveReceipt(ctx context.Context, r message.Receipt) error {
	_, err := s.saveReceipt(ctx, s.db, r)
	return err
}

func (s *Store) saveReceipt(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, r message.Receipt) (bool, error) {
	if strings.TrimSpace(r.MessageID) == "" {
		return false, fmt.Errorf("database: SaveReceipt requires MessageID")
	}
	if r.Timestamp.IsZero() {
		r.Timestamp = time.Now().UTC()
	}
	res, err := db.ExecContext(ctx, `INSERT INTO receipts (message_id, chat_id, sender_id, kind, timestamp)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT(message_id, sender_id, kind) DO NOTHING`,
		r.MessageID, r.ChatID, r.SenderID, r.Kind, r.Timestamp.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return false, fmt.Errorf("database: SaveReceipt %s: %w", r.MessageID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("database: SaveReceipt %s rows affected: %w", r.MessageID, err)
	}
	return n > 0, nil
}

// ListReceipts returns receipts for a message, oldest first.
func (s *Store) ListReceipts(ctx context.Context, messageID string) ([]message.Receipt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT message_id, chat_id, sender_id, kind, timestamp
		FROM receipts WHERE message_id = ? ORDER BY timestamp ASC`, messageID)
	if err != nil {
		return nil, fmt.Errorf("database: ListReceipts: %w", err)
	}
	defer rows.Close()
	out := []message.Receipt{}
	for rows.Next() {
		var r message.Receipt
		var ts string
		if err := rows.Scan(&r.MessageID, &r.ChatID, &r.SenderID, &r.Kind, &ts); err != nil {
			return nil, fmt.Errorf("database: ListReceipts scan: %w", err)
		}
		r.Timestamp = parseTime(ts)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListReceipts rows: %w", err)
	}
	return out, nil
}

// --- media ---

// SaveMedia inserts or replaces a media record by ID. MediaKey is
// deliberately not a column: it is never stored in the app DB.
func (s *Store) SaveMedia(ctx context.Context, m media.Media) error {
	if strings.TrimSpace(m.ID) == "" {
		m.ID = generateID()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO media (id, message_id, kind, mime_type, url, direct_path, local_path, file_sha256, size, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET message_id=excluded.message_id, kind=excluded.kind, mime_type=excluded.mime_type,
			url=excluded.url, direct_path=excluded.direct_path, local_path=excluded.local_path,
			file_sha256=excluded.file_sha256, size=excluded.size`,
		m.ID, m.MessageID, m.Kind, m.MIMEType, m.URL, m.DirectPath, m.LocalPath, m.FileSHA256, m.Size,
		m.CreatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("database: SaveMedia %s: %w", m.ID, err)
	}
	return nil
}

// GetMedia returns a media record by ID.
func (s *Store) GetMedia(ctx context.Context, id string) (media.Media, error) {
	var m media.Media
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT id, message_id, kind, mime_type, url, direct_path, local_path, file_sha256, size, created_at
		FROM media WHERE id = ?`, id).Scan(&m.ID, &m.MessageID, &m.Kind, &m.MIMEType, &m.URL, &m.DirectPath, &m.LocalPath, &m.FileSHA256, &m.Size, &created)
	if err != nil {
		return media.Media{}, fmt.Errorf("database: GetMedia %s: %w", id, err)
	}
	m.CreatedAt = parseTime(created)
	return m, nil
}

// ListMediaByMessage returns media records for a message.
func (s *Store) ListMediaByMessage(ctx context.Context, messageID string) ([]media.Media, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, message_id, kind, mime_type, url, direct_path, local_path, file_sha256, size, created_at
		FROM media WHERE message_id = ? ORDER BY created_at ASC`, messageID)
	if err != nil {
		return nil, fmt.Errorf("database: ListMediaByMessage: %w", err)
	}
	defer rows.Close()
	out := []media.Media{}
	for rows.Next() {
		var m media.Media
		var created string
		if err := rows.Scan(&m.ID, &m.MessageID, &m.Kind, &m.MIMEType, &m.URL, &m.DirectPath, &m.LocalPath, &m.FileSHA256, &m.Size, &created); err != nil {
			return nil, fmt.Errorf("database: ListMediaByMessage scan: %w", err)
		}
		m.CreatedAt = parseTime(created)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListMediaByMessage rows: %w", err)
	}
	return out, nil
}

// --- settings ---

// GetSetting returns a setting value, or sql.ErrNoRows (wrapped) if unset.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err != nil {
		return "", fmt.Errorf("database: GetSetting %s: %w", key, err)
	}
	return value, nil
}

// SetSetting inserts or updates a setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("database: SetSetting requires a key")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		key, value, nowText())
	if err != nil {
		return fmt.Errorf("database: SetSetting %s: %w", key, err)
	}
	return nil
}

// --- accounts / sessions ---

// SaveAccount inserts or updates an account by ID.
func (s *Store) SaveAccount(ctx context.Context, a Account) error {
	if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.JID) == "" {
		return fmt.Errorf("database: SaveAccount requires ID and JID")
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	if a.UpdatedAt.IsZero() {
		a.UpdatedAt = a.CreatedAt
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO accounts (id, jid, display_name, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET jid=excluded.jid, display_name=excluded.display_name, updated_at=excluded.updated_at`,
		a.ID, a.JID, a.DisplayName, a.CreatedAt.UTC().Format(time.RFC3339Nano), a.UpdatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("database: SaveAccount %s: %w", a.ID, err)
	}
	return nil
}

// GetAccount returns an account by ID.
func (s *Store) GetAccount(ctx context.Context, id string) (Account, error) {
	var a Account
	var created, updated string
	err := s.db.QueryRowContext(ctx, `SELECT id, jid, display_name, created_at, updated_at FROM accounts WHERE id = ?`, id).
		Scan(&a.ID, &a.JID, &a.DisplayName, &created, &updated)
	if err != nil {
		return Account{}, fmt.Errorf("database: GetAccount %s: %w", id, err)
	}
	a.CreatedAt = parseTime(created)
	a.UpdatedAt = parseTime(updated)
	return a, nil
}

// SaveSessionRecord inserts or updates a session record by ID.
func (s *Store) SaveSessionRecord(ctx context.Context, rec SessionRecord) error {
	if strings.TrimSpace(rec.ID) == "" {
		return fmt.Errorf("database: SaveSessionRecord requires ID")
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = rec.CreatedAt
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions (id, account_id, device_jid, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET account_id=excluded.account_id, device_jid=excluded.device_jid,
			state=excluded.state, updated_at=excluded.updated_at`,
		rec.ID, rec.AccountID, rec.DeviceJID, rec.State, rec.CreatedAt.UTC().Format(time.RFC3339Nano), rec.UpdatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("database: SaveSessionRecord %s: %w", rec.ID, err)
	}
	return nil
}

// --- scheduled messages / plugin meta ---

// SaveScheduledMessage records a message for future sending.
// Execution is Phase 3; this only records the row.
func (s *Store) SaveScheduledMessage(ctx context.Context, m ScheduledMessage) error {
	if strings.TrimSpace(m.ID) == "" {
		m.ID = generateID()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	if m.Status == "" {
		m.Status = "pending"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO scheduled_messages (id, chat_id, body, send_at, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET chat_id=excluded.chat_id, body=excluded.body,
			send_at=excluded.send_at, status=excluded.status`,
		m.ID, m.ChatID, m.Body, m.SendAt.UTC().Format(time.RFC3339Nano), m.Status, m.CreatedAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("database: SaveScheduledMessage %s: %w", m.ID, err)
	}
	return nil
}

// ListScheduledMessages returns scheduled messages ordered by send time.
func (s *Store) ListScheduledMessages(ctx context.Context, limit, offset int) ([]ScheduledMessage, error) {
	limit, offset = normalizeLimitOffset(limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT id, chat_id, body, send_at, status, created_at
		FROM scheduled_messages ORDER BY send_at ASC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("database: ListScheduledMessages: %w", err)
	}
	defer rows.Close()
	out := []ScheduledMessage{}
	for rows.Next() {
		var m ScheduledMessage
		var sendAt, created string
		if err := rows.Scan(&m.ID, &m.ChatID, &m.Body, &sendAt, &m.Status, &created); err != nil {
			return nil, fmt.Errorf("database: ListScheduledMessages scan: %w", err)
		}
		m.SendAt = parseTime(sendAt)
		m.CreatedAt = parseTime(created)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: ListScheduledMessages rows: %w", err)
	}
	return out, nil
}

// GetPluginMeta returns a plugin metadata value, or an error if unset.
func (s *Store) GetPluginMeta(ctx context.Context, plugin, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM plugin_meta WHERE plugin = ? AND key = ?`, plugin, key).Scan(&value)
	if err != nil {
		return "", fmt.Errorf("database: GetPluginMeta %s/%s: %w", plugin, key, err)
	}
	return value, nil
}

// SetPluginMeta inserts or updates a plugin metadata value.
func (s *Store) SetPluginMeta(ctx context.Context, plugin, key, value string) error {
	if strings.TrimSpace(plugin) == "" || strings.TrimSpace(key) == "" {
		return fmt.Errorf("database: SetPluginMeta requires plugin and key")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO plugin_meta (plugin, key, value, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(plugin, key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		plugin, key, value, nowText())
	if err != nil {
		return fmt.Errorf("database: SetPluginMeta %s/%s: %w", plugin, key, err)
	}
	return nil
}
