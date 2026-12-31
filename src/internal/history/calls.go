package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/ipelmar/Routor/src/internal/contacts"
)

type Call struct {
	Peer        string    `json:"peer"`
	Direction   string    `json:"direction"`
	ConnectedAt time.Time `json:"connected_at"`
}

func (store Store) callLogPath() string {
	return filepath.Join(filepath.Dir(store.Directory), "calls.jsonl")
}

func (store Store) RecordCall(peer, direction string) error {
	if !contacts.ValidID(peer) || (direction != "incoming" && direction != "outgoing") {
		return errors.New("invalid call history entry")
	}
	path := store.callLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	if err := truncateIncompleteRecord(file); err != nil {
		return err
	}
	entry := Call{Peer: peer, Direction: direction, ConnectedAt: time.Now().UTC()}
	if err := json.NewEncoder(file).Encode(entry); err != nil {
		return err
	}
	return file.Sync()
}

// RecentCalls returns up to limit completed connections, newest first.
func (store Store) RecentCalls(limit int) ([]Call, error) {
	if limit <= 0 {
		return nil, nil
	}
	file, err := os.Open(store.callLogPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_SH); err != nil {
		return nil, err
	}
	recent := make([]Call, 0, limit)
	next := 0
	reader := bufio.NewReader(file)
	for {
		line, err := readJournalLine(reader)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		var call Call
		if err := json.Unmarshal(line, &call); err != nil {
			return nil, err
		}
		if !contacts.ValidID(call.Peer) {
			return nil, errors.New("invalid peer in call history")
		}
		if len(recent) < limit {
			recent = append(recent, call)
		} else {
			recent[next] = call
			next = (next + 1) % limit
		}
	}
	if next != 0 {
		recent = append(recent[next:len(recent):len(recent)], recent[:next]...)
	}
	slices.Reverse(recent)
	return recent, nil
}
