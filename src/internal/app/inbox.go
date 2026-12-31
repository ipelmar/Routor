package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"

	"github.com/ipelmar/Relaytor/src/relaytor"
	"github.com/ipelmar/Routor/src/internal/history"
)

var errInvitationHandled = errors.New("this invitation was already handled; resume a saved call or ask the caller to ring again")

func invitationReceipt(store history.Store, invite relaytor.Invite) string {
	digest := sha256.Sum256([]byte(invite))
	return filepath.Join(filepath.Dir(store.Directory), "handled-invites", hex.EncodeToString(digest[:]))
}

// Claim before accepting so two Routor processes cannot use the same invitation.
func claimInvitation(store history.Store, invite relaytor.Invite) error {
	path := invitationReceipt(store, invite)
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return errInvitationHandled
	}
	if err != nil {
		return err
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return err
	}
	folder, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer folder.Close()
	return folder.Sync()
}

type inboxReader interface {
	Incoming(context.Context) (relaytor.IncomingCall, bool, error)
}

func lookupIncomingCall(ctx context.Context, client inboxReader, store history.Store) (relaytor.IncomingCall, bool, error) {
	call, found, err := client.Incoming(ctx)
	if err != nil || !found {
		return call, found, err
	}
	_, err = os.Stat(invitationReceipt(store, call.Invite))
	switch {
	case err == nil:
		return relaytor.IncomingCall{}, false, nil
	case errors.Is(err, os.ErrNotExist):
		return call, true, nil
	default:
		return relaytor.IncomingCall{}, false, err
	}
}

func acceptInvitation(ctx context.Context, client *relaytor.Client, store history.Store, invite relaytor.Invite, options relaytor.SessionOptions) (*relaytor.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := claimInvitation(store, invite); err != nil {
		return nil, err
	}
	return client.Accept(ctx, invite, options)
}
