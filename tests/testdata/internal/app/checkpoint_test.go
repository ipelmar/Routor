package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCallCanReplaceClosedCheckpointOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "active-chat.relaytor")
	if err := os.WriteFile(path, []byte(`{"Version":1,"Closed":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := requireNewChat(path); err != nil {
		t.Fatalf("finished call blocks new call: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("finished state remains: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"Version":1,"Closed":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := requireNewChat(path); err == nil {
		t.Fatal("new call would replace resumable state")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestDiscardCallRejectsExtraArgumentsWithoutDeletingCheckpoint(t *testing.T) {
	dir := t.TempDir()
	checkpoint := filepath.Join(dir, "active-chat.relaytor")
	if err := os.WriteFile(checkpoint, []byte("saved call"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), []string{"-data", dir, "discard-call", "unexpected"}, strings.NewReader(""), io.Discard, io.Discard); err == nil {
		t.Fatal("discard-call accepted extra arguments")
	}
	if _, err := os.Stat(checkpoint); err != nil {
		t.Fatal(err)
	}
}
