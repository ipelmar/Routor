package history

import (
	"encoding/base64"
	"testing"
)

func TestFailPendingKeepsDeliveredAndIncomingHistory(t *testing.T) {
	identity := [32]byte{1}
	peer := base64.RawURLEncoding.EncodeToString(identity[:])
	directory := t.TempDir()
	store := NewStore(directory)
	pending, err := store.Queue(peer, "queued")
	if err != nil {
		t.Fatal(err)
	}
	delivered, err := store.Queue(peer, "received by peer")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetState(peer, delivered.ID, "delivered", ""); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(peer, "them", "reply"); err != nil {
		t.Fatal(err)
	}
	if err := store.FailPending(peer, "connection ended"); err != nil {
		t.Fatal(err)
	}
	reopened := NewStore(directory)
	messages, err := reopened.List(peer)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 3 || messages[0].ID != pending.ID || messages[0].State != "failed" || messages[0].Failure != "connection ended" ||
		messages[1].State != "delivered" || messages[2].Text != "reply" {
		t.Fatalf("unexpected history: %+v", messages)
	}
}
