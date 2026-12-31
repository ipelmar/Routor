package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ipelmar/Relaytor/src/relaytor"
	"github.com/ipelmar/Routor/src/internal/history"
)

type repeatedInbox struct{ call relaytor.IncomingCall }

func (inbox repeatedInbox) Incoming(context.Context) (relaytor.IncomingCall, bool, error) {
	return inbox.call, true, nil
}

func TestHandledInviteStaysHiddenAcrossRoutorRestarts(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "history")
	store := history.NewStore(root)
	inbox := repeatedInbox{relaytor.IncomingCall{Caller: contactIDForTest, Invite: relaytor.Invite(fakeInvite())}}
	for range 2 {
		if _, found, err := lookupIncomingCall(ctx, inbox, store); err != nil || !found {
			t.Fatalf("unhandled invite: found=%t err=%v", found, err)
		}
	}
	if err := claimInvitation(store, inbox.call.Invite); err != nil {
		t.Fatal(err)
	}
	reopened := history.NewStore(root)
	if _, found, err := lookupIncomingCall(ctx, inbox, reopened); err != nil || found {
		t.Fatalf("handled invite reappeared: found=%t err=%v", found, err)
	}
	inbox.call.Invite += "-different"
	if _, found, err := lookupIncomingCall(ctx, inbox, reopened); err != nil || !found {
		t.Fatalf("fresh invite from same peer was filtered: found=%t err=%v", found, err)
	}
}

func TestOnlyOneProcessCanClaimAnInvite(t *testing.T) {
	root := filepath.Join(t.TempDir(), "history")
	invite := relaytor.Invite(fakeInvite())
	var workers sync.WaitGroup
	results := make(chan error, 8)
	for range cap(results) {
		workers.Add(1)
		go func() { defer workers.Done(); results <- claimInvitation(history.NewStore(root), invite) }()
	}
	workers.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, errInvitationHandled) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("%d attempts claimed one invitation", successes)
	}
}
