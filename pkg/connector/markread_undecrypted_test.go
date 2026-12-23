package connector

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	waTypes "go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// CS-134: E2EE read receipt for inbound messages that cannot be decrypted.

const (
	testListedChat = "100005138507508"
	testNow        = 1798027200
)

// The real client and the MetaClient field must fit the contract.
var (
	_ e2eeReadMarker = (*whatsmeow.Client)(nil)
	_                = func(m *MetaClient) *undecryptedReader { return &m.undecryptedRead }
)

type markReadCall struct {
	ids          []waTypes.MessageID
	timestamp    time.Time
	chat, sender waTypes.JID
	extra        []waTypes.ReceiptType
}

type fakeReadMarker struct {
	calls []markReadCall
	err   error
}

func (f *fakeReadMarker) MarkRead(_ context.Context, ids []waTypes.MessageID, timestamp time.Time, chat, sender waTypes.JID, receiptTypeExtra ...waTypes.ReceiptType) error {
	f.calls = append(f.calls, markReadCall{ids, timestamp, chat, sender, receiptTypeExtra})
	return f.err
}

func undecryptable(id, chat string) *events.UndecryptableMessage {
	return &events.UndecryptableMessage{Info: waTypes.MessageInfo{
		ID: id,
		MessageSource: waTypes.MessageSource{
			Chat:   waTypes.JID{User: chat, Server: waTypes.MessengerServer},
			Sender: waTypes.JID{User: chat, Device: 23, Server: waTypes.MessengerServer},
		},
	}}
}

func markOnce(t *testing.T, r *undecryptedReader, f *fakeReadMarker, evt *events.UndecryptableMessage, chats string) (bool, error) {
	t.Helper()
	return r.markRead(context.Background(), f, evt, chats, time.Unix(testNow, 0))
}

func TestUndecryptedMarkReadSendsReceiptForListedPeer(t *testing.T) {
	var r undecryptedReader
	f := &fakeReadMarker{}
	evt := undecryptable("MSG1", testListedChat)
	sent, err := markOnce(t, &r, f, evt, testListedChat)
	if err != nil || !sent {
		t.Fatalf("sent=%v err=%v, want true, nil", sent, err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls=%d, want 1", len(f.calls))
	}
	c := f.calls[0]
	if !reflect.DeepEqual(c.ids, []waTypes.MessageID{"MSG1"}) {
		t.Errorf("ids=%v", c.ids)
	}
	if !c.timestamp.Equal(time.Unix(testNow, 0)) {
		t.Errorf("timestamp=%v", c.timestamp)
	}
	if c.chat != evt.Info.Chat || c.sender != evt.Info.Sender {
		t.Errorf("chat=%v sender=%v", c.chat, c.sender)
	}
	if len(c.extra) != 0 {
		t.Errorf("unexpected receipt type %v", c.extra)
	}
}

func TestUndecryptedMarkReadTrimsChatList(t *testing.T) {
	var r undecryptedReader
	f := &fakeReadMarker{}
	sent, err := markOnce(t, &r, f, undecryptable("MSG1", testListedChat), " 42 , "+testListedChat+" ")
	if err != nil || !sent || len(f.calls) != 1 {
		t.Fatalf("sent=%v err=%v calls=%d", sent, err, len(f.calls))
	}
}

func TestUndecryptedMarkReadSkips(t *testing.T) {
	fromMe := undecryptable("MSG1", testListedChat)
	fromMe.Info.IsFromMe = true
	group := undecryptable("MSG1", testListedChat)
	group.Info.IsGroup = true
	for name, tc := range map[string]struct {
		evt   *events.UndecryptableMessage
		chats string
	}{
		"from me":       {fromMe, testListedChat},
		"group":         {group, testListedChat},
		"unlisted chat": {undecryptable("MSG1", "999"), testListedChat},
		"empty list":    {undecryptable("MSG1", testListedChat), ""},
		"empty user":    {undecryptable("MSG1", ""), ""},
		"partial match": {undecryptable("MSG1", "10000513850750"), testListedChat},
	} {
		t.Run(name, func(t *testing.T) {
			var r undecryptedReader
			f := &fakeReadMarker{}
			sent, err := markOnce(t, &r, f, tc.evt, tc.chats)
			if sent || err != nil || len(f.calls) != 0 {
				t.Fatalf("sent=%v err=%v calls=%d, want no call", sent, err, len(f.calls))
			}
		})
	}
}

func TestUndecryptedMarkReadDeduplicates(t *testing.T) {
	var r undecryptedReader
	f := &fakeReadMarker{}
	evt := undecryptable("MSG1", testListedChat)
	_, _ = markOnce(t, &r, f, evt, testListedChat)
	sent, err := markOnce(t, &r, f, evt, testListedChat)
	if sent || err != nil || len(f.calls) != 1 {
		t.Fatalf("sent=%v err=%v calls=%d, want false, nil, 1", sent, err, len(f.calls))
	}
	sent, err = markOnce(t, &r, f, undecryptable("MSG2", testListedChat), testListedChat)
	if !sent || err != nil || len(f.calls) != 2 {
		t.Fatalf("other ID: sent=%v err=%v calls=%d", sent, err, len(f.calls))
	}
}

func TestUndecryptedMarkReadErrorIsNotRemembered(t *testing.T) {
	var r undecryptedReader
	boom := errors.New("boom")
	f := &fakeReadMarker{err: boom}
	evt := undecryptable("MSG1", testListedChat)
	sent, err := markOnce(t, &r, f, evt, testListedChat)
	if sent || !errors.Is(err, boom) {
		t.Fatalf("sent=%v err=%v, want false, boom", sent, err)
	}
	f.err = nil
	sent, err = markOnce(t, &r, f, evt, testListedChat)
	if !sent || err != nil || len(f.calls) != 2 {
		t.Fatalf("retry: sent=%v err=%v calls=%d", sent, err, len(f.calls))
	}
}

func TestUndecryptedMarkReadSetIsBounded(t *testing.T) {
	var r undecryptedReader
	f := &fakeReadMarker{}
	for i := 0; i < 1002; i++ {
		_, _ = markOnce(t, &r, f, undecryptable(fmt.Sprintf("MSG%d", i), testListedChat), testListedChat)
	}
	sent, err := markOnce(t, &r, f, undecryptable("MSG0", testListedChat), testListedChat)
	if !sent || err != nil {
		t.Fatalf("sent=%v err=%v, want the set to be reset above 1000 entries", sent, err)
	}
}

func TestUndecryptedMarkReadEnvName(t *testing.T) {
	if envMarkUndecryptedReadChats != "MAUTRIX_META_MARK_UNDECRYPTED_READ_CHATS" {
		t.Fatal(envMarkUndecryptedReadChats)
	}
}
