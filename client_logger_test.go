package gotgproto

import (
	"context"
	"testing"

	"github.com/celestix/gotgproto/dispatcher"
	"github.com/celestix/gotgproto/functions"
	"github.com/celestix/gotgproto/storage"
	"github.com/gotd/log"
	"github.com/gotd/log/logzap"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// Compile-time assertion: the fork-only exported constructor must keep its signature.
var _ func(int, string, clientType, dispatcher.Dispatcher, *storage.PeerStorage, telegram.SessionStorage, *ClientOpts) (*Client, error) = NewClientWithStorageDispatcher

// newOfflineClient builds a Client without touching the network or any storage.
func newOfflineClient(logger *zap.Logger) *Client {
	return &Client{
		appId:          1,
		apiHash:        "test-hash",
		Logger:         logger,
		SystemLangCode: "en",
		ClientLangCode: "en",
		ctx:            context.Background(),
	}
}

func TestInitTelegramClientWithZapLogger(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	c := newOfflineClient(zap.New(core))

	c.initTelegramClient(nil, nil)
	if c.Client == nil {
		t.Fatal("initTelegramClient did not create telegram client")
	}

	// The bridge passed to gotd must forward records into the original zap core.
	bridge := logzap.New(c.Logger)
	bridge.Log(context.Background(), log.LevelInfo, "bridge-check")
	if got := logs.FilterMessage("bridge-check").Len(); got != 1 {
		t.Fatalf("logzap bridge forwarded %d records, want 1", got)
	}
}

func TestInitTelegramClientWithNilLogger(t *testing.T) {
	c := newOfflineClient(nil)

	c.initTelegramClient(nil, nil)
	if c.Client == nil {
		t.Fatal("initTelegramClient did not create telegram client with nil logger")
	}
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
