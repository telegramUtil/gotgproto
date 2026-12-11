package gotgproto

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/celestix/gotgproto/dispatcher"
	"github.com/celestix/gotgproto/functions"
	"github.com/celestix/gotgproto/storage"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// Compile-time assertion: the fork-only exported constructor must keep its signature.
var _ func(int, string, clientType, dispatcher.Dispatcher, *storage.PeerStorage, telegram.SessionStorage, *ClientOpts) (*Client, error) = NewClientWithStorageDispatcher

// errSessionLoadSentinel is returned by sentinelSessionStorage.LoadSession.
// It must differ from session.ErrNotFound: gotd treats ErrNotFound as a fresh
// login and would go on to dial Telegram, while any other error makes
// telegram.Client.Run return before touching the network.
var errSessionLoadSentinel = errors.New("test sentinel: session load failed")

// sentinelSessionStorage is an offline session.Storage that always fails to load.
type sentinelSessionStorage struct{}

var _ session.Storage = sentinelSessionStorage{}

func (sentinelSessionStorage) LoadSession(context.Context) ([]byte, error) {
	return nil, errSessionLoadSentinel
}

func (sentinelSessionStorage) StoreSession(context.Context, []byte) error {
	return nil
}

// newOfflineClient builds a Client without touching the network or any storage.
func newOfflineClient(logger *zap.Logger) *Client {
	return &Client{
		appId:          1,
		apiHash:        "test-hash",
		Logger:         logger,
		SystemLangCode: "en",
		ClientLangCode: "en",
		ctx:            context.Background(),
		sessionStorage: sentinelSessionStorage{},
	}
}

// runUntilSessionLoadFails runs the real telegram.Client.Run created by
// initTelegramClient and asserts it stops at LoadSession without calling f.
func runUntilSessionLoadFails(t *testing.T, c *Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var called atomic.Bool
	err := c.Client.Run(ctx, func(context.Context) error {
		called.Store(true)
		return errors.New("callback must not run when session load fails")
	})
	if called.Load() {
		t.Fatal("callback must not run when session load fails")
	}
	if !errors.Is(err, errSessionLoadSentinel) {
		t.Fatalf("Run returned %v, want error wrapping %v", err, errSessionLoadSentinel)
	}
}

func TestInitTelegramClientWithZapLogger(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	c := newOfflineClient(zap.New(core))

	c.initTelegramClient(nil, nil)
	if c.Client == nil {
		t.Fatal("initTelegramClient did not create telegram client")
	}

	runUntilSessionLoadFails(t, c)

	// gotd logs "Starting" through telegram.Options.Logger at the beginning of
	// Run; it reaches the observer core only if initTelegramClient wired c.Logger.
	if got := logs.FilterMessage("Starting").Len(); got < 1 {
		t.Fatalf("observer captured %d %q records from gotd, want >= 1; all: %v",
			got, "Starting", logs.All())
	}
}

func TestInitTelegramClientWithNilLogger(t *testing.T) {
	c := newOfflineClient(nil)

	c.initTelegramClient(nil, nil)
	if c.Client == nil {
		t.Fatal("initTelegramClient did not create telegram client with nil logger")
	}

	runUntilSessionLoadFails(t, c)
}

func TestGetInputFileLocationDocumentEmptyThumbSize(t *testing.T) {
	doc := &tg.Document{
		ID:            42,
		AccessHash:    7,
		FileReference: []byte{1, 2, 3},
	}
	loc, err := functions.GetInputFileLocation(&tg.MessageMediaDocument{Document: doc})
	if err != nil {
		t.Fatalf("GetInputFileLocation returned error: %v", err)
	}
	dl, ok := loc.(*tg.InputDocumentFileLocation)
	if !ok {
		t.Fatalf("GetInputFileLocation returned %T, want *tg.InputDocumentFileLocation", loc)
	}
	if dl.ThumbSize != "" {
		t.Fatalf("ThumbSize = %q, want empty", dl.ThumbSize)
	}
	if dl.ID != doc.ID || dl.AccessHash != doc.AccessHash || string(dl.FileReference) != string(doc.FileReference) {
		t.Fatalf("unexpected location %+v for document %+v", dl, doc)
	}
}
