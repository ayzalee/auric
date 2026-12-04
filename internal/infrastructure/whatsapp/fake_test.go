package whatsapp

import (
	"context"
	"fmt"
	"sync"
	"time"

	"auric/internal/domain/message"
)

// fakeEngine is a test-only Engine. It lives in this _test.go file
// only — there is no fake in non-test code.
type fakeEngine struct {
	mu sync.Mutex

	loggedIn  bool
	connected bool
	// connectErr, if set, is returned by Connect.
	connectErr error
	// connectCalls counts Connect calls.
	connectCalls int
	// qrCodes are emitted by QRChannel.
	qrCodes []string
	// qrNeverClose, if set, makes QRChannel return a channel that
	// never closes and never emits (as a live whatsmeow QR channel
	// does while pairing is pending).
	qrNeverClose bool
	qrCh         chan string

	handlers []func(ctx context.Context, ev Event) bool

	// sent records SendMessage calls.
	sent []fakeSent
	// markedRead records MarkRead calls.
	markedRead []fakeMarkRead
	// presence records SendPresence calls.
	presence []bool
	// loggedOut counts Logout calls.
	loggedOut int
	closed    bool
}

type fakeSent struct {
	to  string
	msg message.Message
}

type fakeMarkRead struct {
	chatID string
	ids    []string
}

func newFakeEngine(loggedIn bool) *fakeEngine {
	return &fakeEngine{loggedIn: loggedIn, qrCodes: []string{"qr-1", "qr-2"}}
}

func (f *fakeEngine) Connect(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connectCalls++
	if f.connectErr != nil {
		return f.connectErr
	}
	f.connected = true
	return nil
}

func (f *fakeEngine) Disconnect() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connected = false
	return nil
}

func (f *fakeEngine) IsConnected() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connected
}

func (f *fakeEngine) IsLoggedIn() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loggedIn
}

func (f *fakeEngine) QRChannel(ctx context.Context) (<-chan string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loggedIn {
		return nil, fmt.Errorf("fake: already logged in")
	}
	if f.qrNeverClose {
		ch := make(chan string)
		f.qrCh = ch
		return ch, nil
	}
	ch := make(chan string, len(f.qrCodes))
	for _, c := range f.qrCodes {
		ch <- c
	}
	close(ch)
	f.qrCh = ch
	return ch, nil
}

func (f *fakeEngine) PairWithCode(ctx context.Context, phone string) (string, error) {
	return "1234-5678", nil
}

func (f *fakeEngine) Logout(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loggedOut++
	f.loggedIn = false
	f.connected = false
	return nil
}

func (f *fakeEngine) SendMessage(ctx context.Context, to string, msg message.Message) (SentMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, fakeSent{to: to, msg: msg})
	return SentMessage{ProtocolID: "3EB0FAKE", ChatID: to, Timestamp: time.Now()}, nil
}

func (f *fakeEngine) MarkRead(ctx context.Context, chatID string, ids []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markedRead = append(f.markedRead, fakeMarkRead{chatID: chatID, ids: ids})
	return nil
}

func (f *fakeEngine) SendPresence(ctx context.Context, available bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.presence = append(f.presence, available)
	return nil
}

func (f *fakeEngine) AddHandler(fn func(ctx context.Context, ev Event) bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handlers = append(f.handlers, fn)
}

func (f *fakeEngine) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.connected = false
	return nil
}

// emit delivers ev to every registered handler, returning the AND of
// their results (mirroring the adapter's ACK fan-out).
func (f *fakeEngine) emit(ev Event) bool {
	f.mu.Lock()
	handlers := append([]func(ctx context.Context, ev Event) bool(nil), f.handlers...)
	f.mu.Unlock()
	ack := true
	for _, h := range handlers {
		if !h(context.Background(), ev) {
			ack = false
		}
	}
	return ack
}

func (f *fakeEngine) setConnected(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connected = v
}

func (f *fakeEngine) setConnectErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connectErr = err
}
