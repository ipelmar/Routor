package messaging

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/ipelmar/Routor/src/internal/history"
	"net"
	"testing"
	"time"
)

const alice = "QkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkJCQkI"
const bob = "Q0NDQ0NDQ0NDQ0NDQ0NDQ0NDQ0NDQ0NDQ0NDQ0NDQ0M"

func waitDelivered(t *testing.T, store history.Store, peer string, count int) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		messages, err := store.List(peer)
		if err != nil {
			t.Fatal(err)
		}
		delivered := 0
		for _, message := range messages {
			if message.Direction == "you" && message.State == "delivered" {
				delivered++
			}
		}
		if delivered == count {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("delivery timed out: %+v", messages)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
func TestOfflineQueueDeliveredBothDirections(t *testing.T) {
	a := history.NewStore(t.TempDir())
	b := history.NewStore(t.TempDir())
	for i := 0; i < 3; i++ {
		if _, err := a.Queue(bob, "from alice"); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Queue(alice, "from bob"); err != nil {
			t.Fatal(err)
		}
	}
	// Reopen the stores, as after an application restart.
	a = history.NewStore(a.Directory)
	b = history.NewStore(b.Directory)
	left, right := net.Pipe()
	first := Start(context.Background(), left, bob, a)
	second := Start(context.Background(), right, alice, b)
	defer first.Close()
	defer second.Close()
	waitDelivered(t, a, bob, 3)
	waitDelivered(t, b, alice, 3)
	messages, _ := a.List(bob)
	if len(messages) != 6 {
		t.Fatalf("messages=%d", len(messages))
	}
}
func TestLostAcknowledgementRetriesWithoutDuplicate(t *testing.T) {
	a := history.NewStore(t.TempDir())
	b := history.NewStore(t.TempDir())
	if _, err := a.Queue(bob, "persist before acknowledging"); err != nil {
		t.Fatal(err)
	}
	left, right := net.Pipe()
	first := Start(context.Background(), left, bob, a)
	go func() {
		defer right.Close()
		scanner := bufio.NewScanner(right)
		scanner.Scan()
		json.NewEncoder(right).Encode(frame{Version: 1, Kind: "hello"})
		scanner.Scan()
		var message frame
		json.Unmarshal(scanner.Bytes(), &message)
		b.Receive(alice, message.ID, message.Text)
		// Drop the connection after persistence but before the acknowledgement.
	}()
	select {
	case <-first.Done:
	case <-time.After(5 * time.Second):
		t.Fatal("session did not close")
	}
	messages, _ := a.List(bob)
	if messages[0].State != "failed" {
		t.Fatal(messages)
	}
	left, right = net.Pipe()
	first = Start(context.Background(), left, bob, history.NewStore(a.Directory))
	second := Start(context.Background(), right, alice, history.NewStore(b.Directory))
	defer first.Close()
	defer second.Close()
	waitDelivered(t, a, bob, 1)
	received, _ := b.List(alice)
	if len(received) != 1 {
		t.Fatalf("duplicate delivery: %+v", received)
	}
}
