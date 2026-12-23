package connector

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	waTypes "go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Inbound messages that fail to decrypt never reach the bridge database, so
// Matrix read receipts cannot cover them. For the listed chats, send the E2EE
// read receipt directly by message ID.
const envMarkUndecryptedReadChats = "MAUTRIX_META_MARK_UNDECRYPTED_READ_CHATS"

const maxRememberedUndecrypted = 1000

type e2eeReadMarker interface {
	MarkRead(ctx context.Context, ids []waTypes.MessageID, timestamp time.Time, chat, sender waTypes.JID, receiptTypeExtra ...waTypes.ReceiptType) error
}

// undecryptedReader remembers receipted message IDs (decrypt retries repeat them).
type undecryptedReader struct {
	mu   sync.Mutex
	sent map[waTypes.MessageID]struct{}
}

func (r *undecryptedReader) markRead(ctx context.Context, marker e2eeReadMarker, evt *events.UndecryptableMessage, chats string, now time.Time) (bool, error) {
	info := evt.Info
	listed := slices.ContainsFunc(strings.Split(chats, ","), func(chat string) bool {
		chat = strings.TrimSpace(chat)
		return chat != "" && chat == info.Chat.User
	})
	if !listed || info.IsFromMe || info.IsGroup || !r.reserve(info.ID) {
		return false, nil
	}
	err := marker.MarkRead(ctx, []waTypes.MessageID{info.ID}, now, info.Chat, info.Sender)
	if err != nil {
		r.forget(info.ID)
		return false, err
	}
	return true, nil
}

func (r *undecryptedReader) reserve(id waTypes.MessageID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.sent[id]; ok {
		return false
	}
	if r.sent == nil || len(r.sent) >= maxRememberedUndecrypted {
		r.sent = make(map[waTypes.MessageID]struct{})
	}
	r.sent[id] = struct{}{}
	return true
}

func (r *undecryptedReader) forget(id waTypes.MessageID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sent, id)
}
