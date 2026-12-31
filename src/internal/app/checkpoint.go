package app

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ipelmar/Relaytor/src/relaytor"
	"github.com/ipelmar/Routor/src/internal/history"
)

func chatCheckpoint(store history.Store) string {
	if store.Directory == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(store.Directory), "active-chat.relaytor")
}

func requireNewChat(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	removed, err := relaytor.RemoveClosedCheckpoint(path)
	if err != nil {
		return err
	}
	if removed {
		return nil
	}
	return errors.New("a saved call exists; use Resume saved call or Discard saved call")
}

func discardChat(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("saved call is still in use")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func chatSessionOptions(path string, onProgress func(string)) relaytor.SessionOptions {
	return relaytor.SessionOptions{
		StatePath:                path,
		OnProgress:               onProgress,
		MinimumPathsPerDirection: 1,
		Recovery:                 relaytor.RecoveryOptions{SetupTimeout: 60 * time.Second},
	}
}
