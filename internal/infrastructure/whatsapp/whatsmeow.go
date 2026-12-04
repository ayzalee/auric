package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"auric/internal/config"
	"auric/internal/domain/message"

	_ "modernc.org/sqlite" // driver "sqlite" for the whatsmeow sqlstore

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// WhatsmeowEngine adapts upstream whatsmeow to the Engine interface.
// It is the only type in Auric that touches whatsmeow.
//
// Persistence ACK: the engine registers ONE handler with whatsmeow via
// AddEventHandlerWithSuccessStatus and fans each event out to every
// handler registered through AddHandler. It returns true to whatsmeow
// ONLY when every registered handler returned true. The event
// processor's handler persists the message before returning true, so a
// message is ACKed to WhatsApp only after durable storage; if any
// handler returns false (e.g. the store write failed) the adapter
// returns false and WhatsApp may redeliver the message.
//
// The whatsmeow sqlstore lives in its own SQLite file
// (config.WhatsAppDBPath) and never shares a database with the app
// Store. The client does NOT auto-reconnect: EnableAutoReconnect is
// off, because the ConnectionManager owns reconnect policy (capped
// exponential backoff, permanent disconnects go to Failed).
// SynchronousAck is on, so WhatsApp message ACKs are only sent after
// all event handlers have returned.
type WhatsmeowEngine struct {
	client    *whatsmeow.Client
	container *sqlstore.Container
	device    *store.Device
	log       *slog.Logger

	mu       sync.Mutex
	handlers []func(ctx context.Context, ev Event) bool
	closed   bool
}

// NewWhatsmeowEngine opens the whatsmeow sqlstore on SQLite (driver
// "sqlite", DSN built from cfg.WhatsAppDBPath), loads the first device
// or creates a new one, and builds the whatsmeow client. It does not
// connect: call Connect (after QRChannel when not logged in) to do so.
func NewWhatsmeowEngine(ctx context.Context, cfg config.Config, log *slog.Logger) (*WhatsmeowEngine, error) {
	return NewWhatsmeowEngineWithDBPath(ctx, cfg.WhatsAppDBPath, log)
}

// NewWhatsmeowEngineWithDBPath is NewWhatsmeowEngine with the
// whatsmeow database path given directly. Tests use this with a temp
// directory path; production code passes cfg.WhatsAppDBPath through
// NewWhatsmeowEngine.
func NewWhatsmeowEngineWithDBPath(ctx context.Context, dbPath string, log *slog.Logger) (*WhatsmeowEngine, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, fmt.Errorf("whatsapp: whatsmeow database path must not be empty")
	}
	if log == nil {
		log = slog.Default()
	}
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("whatsapp: create whatsmeow db dir: %w", err)
		}
	}
	// The sqlstore opens its own database/sql handle, so the DSN must
	// enable foreign keys on every connection: sqlstore.Upgrade
	// refuses to run on SQLite without them.
	dsn := "file:" + dbPath + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	container, err := sqlstore.New(ctx, "sqlite", dsn, slogLogger{log: log})
	if err != nil {
		return nil, fmt.Errorf("whatsapp: open whatsmeow sqlstore: %w", err)
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		return nil, fmt.Errorf("whatsapp: load device: %w", err)
	}
	if device == nil {
		_ = container.Close()
		return nil, fmt.Errorf("whatsapp: sqlstore returned no device")
	}
	// SendPresence requires a non-empty push name; "Auric" is the
	// provisional brand for this client.
	if device.PushName == "" {
		device.PushName = "Auric"
	}

	client := whatsmeow.NewClient(device, slogLogger{log: log})
	client.EnableAutoReconnect = false // ConnectionManager owns reconnects
	client.SynchronousAck = true       // ACK only after handlers return

	e := &WhatsmeowEngine{
		client:    client,
		container: container,
		device:    device,
		log:       log,
	}
	// The single whatsmeow handler fans out to all registered
	// handlers; its bool is the persistence ACK (see package doc).
	client.AddEventHandlerWithSuccessStatus(func(evt any) bool {
		evs := translateEvents(evt)
		if len(evs) == 0 {
			// Unrecognised event shapes are not persistence-relevant;
			// ACK them so they do not block the handler queue.
			return true
		}
		e.mu.Lock()
		handlers := append([]func(ctx context.Context, ev Event) bool(nil), e.handlers...)
		e.mu.Unlock()
		ack := true
		for _, ev := range evs {
			for _, h := range handlers {
				// Call every handler even after one returns false, so
				// state transitions (e.g. Connected) still run when a
				// persist fails; the combined result is still false.
				if !h(context.Background(), ev) {
					ack = false
				}
			}
		}
		return ack
	})
	return e, nil
}

// Connect opens the WhatsApp websocket. When the device is not logged
// in, the caller must have obtained a QR channel via QRChannel first:
// whatsmeow requires GetQRChannel to be called before Connect.
// Connect is idempotent: connecting an already-connected client is a
// no-op.
func (e *WhatsmeowEngine) Connect(ctx context.Context) error {
	if e.client.IsConnected() {
		return nil
	}
	if err := e.client.ConnectContext(ctx); err != nil {
		if errors.Is(err, whatsmeow.ErrAlreadyConnected) {
			return nil
		}
		return fmt.Errorf("whatsapp: connect: %w", err)
	}
	return nil
}

// Disconnect closes the websocket silently (whatsmeow emits no
// Disconnected event for a manual disconnect). It is idempotent.
func (e *WhatsmeowEngine) Disconnect() error {
	e.client.Disconnect()
	return nil
}

// IsConnected reports whether the websocket is open.
func (e *WhatsmeowEngine) IsConnected() bool { return e.client.IsConnected() }

// IsLoggedIn reports whether the device has a paired identity
// (Store.ID != nil), i.e. whether a session can be restored without
// a QR scan.
func (e *WhatsmeowEngine) IsLoggedIn() bool { return e.client.IsLoggedIn() }

// QRChannel returns a channel emitting QR code strings for pairing.
// It MUST be called before Connect when the device is not logged in.
// The channel closes when pairing succeeds, times out, or fails; a
// pairing error closes the channel after the error is logged. Callers
// must drain the channel: whatsmeow stops emitting (and disconnects)
// if it fills.
func (e *WhatsmeowEngine) QRChannel(ctx context.Context) (<-chan string, error) {
	ch, err := e.client.GetQRChannel(ctx)
	if err != nil {
		return nil, fmt.Errorf("whatsapp: QR channel: %w", err)
	}
	out := make(chan string, 8)
	go func() {
		defer close(out)
		for {
			// Watch ctx while waiting for the next QR item: the
			// whatsmeow channel only closes on disconnect, so a
			// cancelled context must end this goroutine (and close
			// out, unblocking forwarders) rather than waiting for
			// the next QR rotation.
			select {
			case <-ctx.Done():
				return
			case item, ok := <-ch:
				if !ok {
					return
				}
				switch item.Event {
				case whatsmeow.QRChannelEventCode:
					select {
					case out <- item.Code:
					case <-ctx.Done():
						return
					}
				case whatsmeow.QRChannelEventError:
					e.log.Error("whatsapp: QR pairing error", "error", item.Error)
					return
				default:
					// "success", "timeout" and other terminal items:
					// pairing is over, close the channel.
					if item.Event != "" {
						e.log.Debug("whatsapp: QR channel ended", "event", item.Event)
					}
					return
				}
			}
		}
	}()
	return out, nil
}

// PairWithCode generates an 8-digit pairing code for the given phone
// number (international format, digits only; a leading 0 is rejected
// by WhatsApp). The client must already be connected — PairPhone
// requires the login websocket — so this connects first when needed,
// draining the QR channel in the background (the codes are ignored:
// the user enters the pairing code on the phone instead of scanning).
// The code expires when the QR codes run out (~160s), so callers
// should generate it immediately before showing it to the user.
func (e *WhatsmeowEngine) PairWithCode(ctx context.Context, phone string) (string, error) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	if len(digits) <= 6 {
		return "", fmt.Errorf("whatsapp: pair with code: phone number %q is too short, use international format", phone)
	}
	if strings.HasPrefix(digits, "0") {
		return "", fmt.Errorf("whatsapp: pair with code: phone number must be in international format without a leading 0")
	}
	if e.IsLoggedIn() {
		return "", fmt.Errorf("whatsapp: pair with code: device is already logged in")
	}
	if !e.client.IsConnected() {
		// PairPhone needs the websocket up and the QR flow started.
		qrCh, err := e.QRChannel(ctx)
		if err != nil {
			return "", fmt.Errorf("whatsapp: pair with code: %w", err)
		}
		go func() {
			for range qrCh {
			}
		}()
		if err := e.Connect(ctx); err != nil {
			return "", fmt.Errorf("whatsapp: pair with code: connect: %w", err)
		}
	}
	// PairPhone is the upstream name for pair-code linking; there is
	// no PairWithCode in whatsmeow. Chrome is a common, server-accepted
	// client type/display pair.
	code, err := e.client.PairPhone(ctx, digits, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		return "", fmt.Errorf("whatsapp: pair with code: %w", err)
	}
	return code, nil
}

// Logout removes this device from the phone's linked devices and
// deletes the local device identity. After Logout the next Connect
// requires pairing again.
func (e *WhatsmeowEngine) Logout(ctx context.Context) error {
	if err := e.client.Logout(ctx); err != nil {
		return fmt.Errorf("whatsapp: logout: %w", err)
	}
	return nil
}

// SendMessage sends a text message. Phase 1 is text only: the body is
// sent as a Conversation, or as an ExtendedTextMessage with a quote
// (ContextInfo) when msg.QuotedID is set. It returns the server
// protocol ID and timestamp.
func (e *WhatsmeowEngine) SendMessage(ctx context.Context, to string, msg message.Message) (SentMessage, error) {
	if strings.TrimSpace(msg.Body) == "" {
		return SentMessage{}, fmt.Errorf("whatsapp: send: message body must not be empty")
	}
	toJID, err := parseJID(to)
	if err != nil {
		return SentMessage{}, fmt.Errorf("whatsapp: send: %w", err)
	}
	waMsg := &waE2E.Message{}
	if msg.QuotedID != "" {
		waMsg.ExtendedTextMessage = &waE2E.ExtendedTextMessage{
			Text: protoString(msg.Body),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID: protoString(msg.QuotedID),
			},
		}
	} else {
		waMsg.Conversation = protoString(msg.Body)
	}
	resp, err := e.client.SendMessage(ctx, toJID, waMsg)
	if err != nil {
		return SentMessage{}, fmt.Errorf("whatsapp: send to %s: %w", to, err)
	}
	return SentMessage{
		ProtocolID: string(resp.ID),
		ChatID:     to,
		Timestamp:  resp.Timestamp,
	}, nil
}

// MarkRead sends a read receipt for ids in chatID. For DMs the sender
// is the chat peer; for groups the interface carries no per-message
// sender, so no participant is attached (whatsmeow only uses the
// sender as the group participant attribute) — group read receipts
// therefore go out without a participant and may not mark every
// message read. Callers that know the sender should send one MarkRead
// per sender; extending this interface with a sender is a Phase 2
// consideration.
func (e *WhatsmeowEngine) MarkRead(ctx context.Context, chatID string, ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("whatsapp: mark read: no message ids given")
	}
	chatJID, err := parseJID(chatID)
	if err != nil {
		return fmt.Errorf("whatsapp: mark read: %w", err)
	}
	msgIDs := make([]types.MessageID, len(ids))
	for i, id := range ids {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("whatsapp: mark read: empty message id at index %d", i)
		}
		msgIDs[i] = types.MessageID(id)
	}
	sender := types.JID{}
	if chatJID.Server == types.DefaultUserServer || chatJID.Server == types.HiddenUserServer {
		sender = chatJID
	}
	if err := e.client.MarkRead(ctx, msgIDs, time.Now(), chatJID, sender); err != nil {
		return fmt.Errorf("whatsapp: mark read in %s: %w", chatID, err)
	}
	return nil
}

// SendPresence marks the client online (available) or offline.
func (e *WhatsmeowEngine) SendPresence(ctx context.Context, available bool) error {
	state := types.PresenceUnavailable
	if available {
		state = types.PresenceAvailable
	}
	if err := e.client.SendPresence(ctx, state); err != nil {
		return fmt.Errorf("whatsapp: send presence: %w", err)
	}
	return nil
}

// AddHandler registers a handler invoked for every translated event.
// The returned bool is the persistence ACK: the adapter returns true
// to whatsmeow only if every registered handler returns true.
func (e *WhatsmeowEngine) AddHandler(fn func(ctx context.Context, ev Event) bool) {
	if fn == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handlers = append(e.handlers, fn)
}

// Close disconnects the client and closes the whatsmeow sqlstore. It
// is idempotent.
func (e *WhatsmeowEngine) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return nil
	}
	e.closed = true
	e.mu.Unlock()
	e.client.Disconnect()
	if err := e.container.Close(); err != nil {
		return fmt.Errorf("whatsapp: close sqlstore: %w", err)
	}
	return nil
}

// parseJID parses a "user@server" JID string. It rejects empty input,
// missing parts, and (for sending) device-specific AD-JIDs, which
// WhatsApp refuses as recipients.
func parseJID(s string) (types.JID, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return types.JID{}, fmt.Errorf("empty JID")
	}
	jid, err := types.ParseJID(s)
	if err != nil {
		return types.JID{}, fmt.Errorf("invalid JID %q: %w", s, err)
	}
	if jid.User == "" || jid.Server == "" {
		return types.JID{}, fmt.Errorf("invalid JID %q: missing user or server", s)
	}
	if jid.Device != 0 {
		return types.JID{}, fmt.Errorf("invalid JID %q: device-specific JIDs cannot be messaged", s)
	}
	return jid, nil
}

func protoString(s string) *string { return &s }

// translateEvents converts a whatsmeow event to typed Events. It never
// panics on unexpected shapes: unknown event types produce no Events,
// and a Message with an unrecognised payload becomes Type "unknown"
// with an empty body. One whatsmeow event can expand to several typed
// events (a receipt may cover many message ids: one Event per id).
func translateEvents(evt any) []Event {
	now := time.Now()
	one := func(ev Event) []Event { return []Event{ev} }
	switch v := evt.(type) {
	case *events.Message:
		return one(Event{Kind: EventMessage, Message: translateMessage(v), ChatID: chatIDOf(v), At: now})
	case *events.Receipt:
		return translateReceipts(v, now)
	case *events.Connected:
		return one(Event{Kind: EventConnected, At: now})
	case *events.Disconnected:
		return one(Event{Kind: EventDisconnected, Reason: "disconnected", At: now})
	case *events.LoggedOut:
		return one(Event{Kind: EventLoggedOut, Reason: fmt.Sprintf("logged out (reason %d)", v.Reason), At: now})
	case *events.StreamReplaced:
		// Permanent: another client took over this session.
		return one(Event{Kind: EventDisconnected, Reason: "permanent: stream_replaced", At: now})
	case *events.ClientOutdated:
		return one(Event{Kind: EventDisconnected, Reason: "permanent: client_outdated", At: now})
	case *events.TemporaryBan:
		return one(Event{Kind: EventDisconnected, Reason: fmt.Sprintf("permanent: temporary_ban: %s", v.String()), At: now})
	case *events.ConnectFailure:
		return one(Event{Kind: EventDisconnected, Reason: fmt.Sprintf("permanent: connect_failure: %s", v.Message), At: now})
	case *events.QR:
		code := ""
		if len(v.Codes) > 0 {
			code = v.Codes[0]
		}
		return one(Event{Kind: EventQR, QRCode: code, At: now})
	case *events.PairSuccess:
		return one(Event{Kind: EventPairSuccess, ChatID: v.ID.String(), At: now})
	case *events.HistorySync:
		return one(Event{Kind: EventHistorySync, At: now})
	case *events.Presence:
		return one(Event{Kind: EventPresence, ChatID: v.From.String(), At: now})
	case *events.ChatPresence:
		return one(Event{Kind: EventPresence, ChatID: v.Chat.String(), At: now})
	default:
		// UndecryptableMessage, GroupInfo, Contact, etc.: not part of
		// the Phase 1 typed surface. Never a crash and never a
		// blocked ACK.
		return nil
	}
}

func chatIDOf(v *events.Message) string {
	if v == nil {
		return ""
	}
	return v.Info.Chat.String()
}

// translateMessage unwraps edited/ephemeral/view-once envelopes
// best-effort (whatsmeow's UnwrapRaw) and extracts the text and type.
// A nil proto message, or a proto with no recognised content, yields
// Type "unknown" with an empty body rather than an error.
func translateMessage(v *events.Message) *message.Message {
	if v == nil {
		return nil
	}
	// UnwrapRaw is idempotent: it re-derives Message from RawMessage,
	// so calling it on an already-unwrapped event is safe. Only do so
	// when a RawMessage is present; events without one (e.g. built by
	// hand in tests) already carry the unwrapped Message.
	unwrapped := v
	if v.RawMessage != nil {
		unwrapped = v.UnwrapRaw()
	}
	m := &message.Message{
		ProtocolID: string(unwrapped.Info.ID),
		ChatID:     unwrapped.Info.Chat.String(),
		SenderID:   unwrapped.Info.Sender.String(),
		IsFromMe:   unwrapped.Info.IsFromMe,
		Timestamp:  unwrapped.Info.Timestamp,
		IsEdited:   unwrapped.IsEdit,
		CreatedAt:  time.Now(),
	}
	if m.ProtocolID != "" && m.ChatID != "" {
		m.ID = m.ChatID + ":" + m.ProtocolID
	}
	if unwrapped.Info.Type == "revoke" {
		m.IsRevoked = true
	}
	if pm := unwrapped.Message.GetProtocolMessage(); pm != nil && pm.Type != nil && *pm.Type == waE2E.ProtocolMessage_REVOKE {
		m.IsRevoked = true
	}
	// Unwrap envelopes a second time here: UnwrapRaw covers the
	// RawMessage path, but events without a RawMessage (or with a
	// wrapper UnwrapRaw did not reach) still need unwrapping.
	inner, edited := unwrapProto(unwrapped.Message)
	if edited {
		m.IsEdited = true
	}
	body, typ, quoted := extractContent(inner)
	m.Body = body
	m.Type = typ
	m.QuotedID = quoted
	return m
}

// unwrapProto strips DeviceSent/Ephemeral/ViewOnce/Edited/etc.
// envelopes best-effort, returning the innermost message and whether
// an EditedMessage envelope was crossed. It mirrors whatsmeow's
// UnwrapRaw for the case where no RawMessage is available.
func unwrapProto(m *waE2E.Message) (*waE2E.Message, bool) {
	edited := false
	for m != nil {
		switch {
		case m.GetDeviceSentMessage().GetMessage() != nil:
			m = m.GetDeviceSentMessage().GetMessage()
		case m.GetBotInvokeMessage().GetMessage() != nil:
			m = m.GetBotInvokeMessage().GetMessage()
		case m.GetEphemeralMessage().GetMessage() != nil:
			m = m.GetEphemeralMessage().GetMessage()
		case m.GetViewOnceMessage().GetMessage() != nil:
			m = m.GetViewOnceMessage().GetMessage()
		case m.GetViewOnceMessageV2().GetMessage() != nil:
			m = m.GetViewOnceMessageV2().GetMessage()
		case m.GetViewOnceMessageV2Extension().GetMessage() != nil:
			m = m.GetViewOnceMessageV2Extension().GetMessage()
		case m.GetDocumentWithCaptionMessage().GetMessage() != nil:
			m = m.GetDocumentWithCaptionMessage().GetMessage()
		case m.GetGroupMentionedMessage().GetMessage() != nil:
			m = m.GetGroupMentionedMessage().GetMessage()
		case m.GetEditedMessage().GetMessage() != nil:
			m = m.GetEditedMessage().GetMessage()
			edited = true
		default:
			return m, edited
		}
	}
	return m, edited
}

// extractContent returns the text body, domain type, and quoted
// message id for a proto message. Media types are classified but
// their bodies stay empty in Phase 1 — media download is not yet
// implemented, so there is no caption/body to extract for them beyond
// a text caption when present.
func extractContent(protoMsg *waE2E.Message) (body string, typ message.Type, quotedID string) {
	if protoMsg == nil {
		return "", message.TypeUnknown, ""
	}
	// Protocol messages carry revokes/edits/reactions, not content.
	// GetType defaults to REVOKE when the type field is absent, so
	// only treat an explicitly-set REVOKE as a revoke.
	if pm := protoMsg.GetProtocolMessage(); pm != nil {
		if pm.Type != nil && *pm.Type == waE2E.ProtocolMessage_REVOKE {
			return "", message.TypeUnknown, ""
		}
		if edited := pm.GetEditedMessage(); edited != nil {
			return extractContent(edited)
		}
	}
	if text := protoMsg.GetConversation(); text != "" {
		return text, message.TypeText, quotedOf(protoMsg.GetExtendedTextMessage())
	}
	if ext := protoMsg.GetExtendedTextMessage(); ext != nil {
		return ext.GetText(), message.TypeText, quotedOf(ext)
	}
	// Media / structured types: classify, keep any caption as body.
	if img := protoMsg.GetImageMessage(); img != nil {
		return img.GetCaption(), message.TypeImage, ""
	}
	if vid := protoMsg.GetVideoMessage(); vid != nil {
		return vid.GetCaption(), message.TypeVideo, ""
	}
	if aud := protoMsg.GetAudioMessage(); aud != nil {
		return "", message.TypeAudio, ""
	}
	if doc := protoMsg.GetDocumentMessage(); doc != nil {
		return doc.GetCaption(), message.TypeDocument, ""
	}
	if protoMsg.GetStickerMessage() != nil {
		return "", message.TypeSticker, ""
	}
	if protoMsg.GetLocationMessage() != nil {
		return "", message.TypeLocation, ""
	}
	if protoMsg.GetContactMessage() != nil {
		return "", message.TypeContact, ""
	}
	if protoMsg.GetPollCreationMessage() != nil || protoMsg.GetPollCreationMessageV2() != nil || protoMsg.GetPollCreationMessageV3() != nil {
		return "", message.TypePoll, ""
	}
	return "", message.TypeUnknown, ""
}

func quotedOf(ext *waE2E.ExtendedTextMessage) string {
	if ext == nil || ext.ContextInfo == nil {
		return ""
	}
	return ext.ContextInfo.GetStanzaID()
}

// translateReceipts expands a whatsmeow receipt (possibly many message
// ids) into one Event per id.
func translateReceipts(v *events.Receipt, now time.Time) []Event {
	if v == nil || len(v.MessageIDs) == 0 {
		return nil
	}
	kind := "delivered"
	switch v.Type {
	case types.ReceiptTypeRead, types.ReceiptTypeReadSelf:
		kind = "read"
	case types.ReceiptTypePlayed, types.ReceiptTypePlayedSelf:
		kind = "played"
	}
	chatID := v.Chat.String()
	sender := v.Sender.String()
	if v.MessageSender.String() != "" {
		sender = v.MessageSender.String()
	}
	evs := make([]Event, 0, len(v.MessageIDs))
	for _, id := range v.MessageIDs {
		evs = append(evs, Event{
			Kind: EventReceipt,
			Receipt: &message.Receipt{
				MessageID: string(id),
				ChatID:    chatID,
				SenderID:  sender,
				Kind:      kind,
				Timestamp: v.Timestamp,
			},
			ChatID: chatID,
			At:     now,
		})
	}
	return evs
}

// slogLogger adapts a *slog.Logger to whatsmeow's waLog.Logger
// interface so the protocol library logs through the app logger.
type slogLogger struct {
	log *slog.Logger
}

func (l slogLogger) Warnf(msg string, args ...any)  { l.log.Warn(fmt.Sprintf(msg, args...)) }
func (l slogLogger) Errorf(msg string, args ...any) { l.log.Error(fmt.Sprintf(msg, args...)) }
func (l slogLogger) Infof(msg string, args ...any)  { l.log.Info(fmt.Sprintf(msg, args...)) }
func (l slogLogger) Debugf(msg string, args ...any) { l.log.Debug(fmt.Sprintf(msg, args...)) }
func (l slogLogger) Sub(module string) waLog.Logger {
	return slogLogger{log: l.log.With("module", module)}
}
