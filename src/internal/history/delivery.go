package history

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ipelmar/Routor/src/internal/contacts"
)

func ValidMessageID(id string) bool {
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == 16 && hex.EncodeToString(decoded) == id
}
func ValidText(text string) bool {
	if text == "" || len(text) > 4096 || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Serialize read-modify-append operations across independent processes.
func (store Store) transaction(peer string, update func([]Message) (*Message, error)) error {
	return store.withDeliveryLock(peer, func() error {
		messages, err := store.List(peer)
		if err != nil {
			return err
		}
		record, err := update(messages)
		if err != nil || record == nil {
			return err
		}
		return store.appendRecord(peer, *record)
	})
}

func (store Store) withDeliveryLock(peer string, update func() error) error {
	if !contacts.ValidID(peer) {
		return errors.New("invalid contact ID")
	}
	if err := os.MkdirAll(store.Directory, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(store.Directory, peer+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	return update()
}
func (store Store) Queue(peer, text string) (Message, error) {
	if !ValidText(text) {
		return Message{}, errors.New("message must be plain text up to 4096 bytes")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Message{}, err
	}
	message := Message{ID: hex.EncodeToString(id[:]), Time: time.Now().UTC(), Direction: "you", Text: text, State: "pending"}
	if !contacts.ValidID(peer) {
		return Message{}, errors.New("invalid contact ID")
	}
	err := store.appendRecord(peer, message)
	return message, err
}
func (store Store) Receive(peer, id, text string) error {
	if !ValidMessageID(id) || !ValidText(text) {
		return errors.New("invalid message")
	}
	return store.transaction(peer, func(messages []Message) (*Message, error) {
		for _, message := range messages {
			if message.Direction == "them" && message.ID == id {
				if message.Text != text {
					return nil, errors.New("message ID reused with different text")
				}
				return nil, nil
			}
		}
		return &Message{ID: id, Time: time.Now().UTC(), Direction: "them", Text: text, State: "received"}, nil
	})
}
func (store Store) SetState(peer, id, state, failure string) error {
	return store.transaction(peer, func(messages []Message) (*Message, error) {
		for _, message := range messages {
			if message.ID == id && message.Direction == "you" {
				if message.State == "delivered" || (message.State == state && message.Failure == failure) {
					return nil, nil
				}
				message.State = state
				message.Failure = failure
				return &message, nil
			}
		}
		return nil, errors.New("unknown outgoing message")
	})
}
func (store Store) Conversations() ([]string, error) {
	entries, err := os.ReadDir(store.Directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var peers []string
	for _, entry := range entries {
		peer := strings.TrimSuffix(entry.Name(), ".jsonl")
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".jsonl") && contacts.ValidID(peer) {
			peers = append(peers, peer)
		}
	}
	return peers, nil
}

// FailPending updates the outbox with one read and one durable append.
func (store Store) FailPending(peer, reason string) error {
	return store.withDeliveryLock(peer, func() error {
		messages, err := store.List(peer)
		if err != nil {
			return err
		}
		var failed []Message
		for _, message := range messages {
			if message.Direction != "you" || message.ID == "" || message.State == "delivered" ||
				(message.State == "failed" && message.Failure == reason) {
				continue
			}
			message.State = "failed"
			message.Failure = reason
			failed = append(failed, message)
		}
		return store.appendRecords(peer, failed)
	})
}
