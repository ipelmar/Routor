package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/ipelmar/Routor/src/internal/contacts"
)

type Message struct {
	ID        string    `json:"id,omitempty"`
	State     string    `json:"state,omitempty"`
	Failure   string    `json:"failure,omitempty"`
	Time      time.Time `json:"time"`
	Direction string    `json:"direction"`
	Text      string    `json:"text"`
}

type Store struct {
	Directory string
	mutex     *sync.Mutex
}

func NewStore(directory string) Store {
	return Store{Directory: directory, mutex: &sync.Mutex{}}
}

func (store Store) Append(contactID, direction, text string) error {
	if !contacts.ValidID(contactID) {
		return errors.New("invalid Relaytor contact ID")
	}
	if direction != "you" && direction != "them" {
		return errors.New("invalid message direction")
	}
	return store.appendRecord(contactID, Message{Time: time.Now().UTC(), Direction: direction, Text: text})
}

func (store Store) appendRecord(contactID string, message Message) error {
	return store.appendRecords(contactID, []Message{message})
}

func (store Store) appendRecords(contactID string, messages []Message) error {
	if len(messages) == 0 {
		return nil
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	for _, message := range messages {
		if err := encoder.Encode(message); err != nil {
			return err
		}
	}
	encoded := buffer.Bytes()
	store.lock()
	defer store.unlock()
	if err := os.MkdirAll(store.Directory, 0700); err != nil {
		return err
	}
	path := filepath.Join(store.Directory, contactID+".jsonl")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		file.Close()
		return err
	}
	if err := truncateIncompleteRecord(file); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	written, writeError := file.Write(encoded)
	if writeError == nil && written != len(encoded) {
		writeError = io.ErrShortWrite
	}
	syncError := file.Sync()
	closeError := file.Close()
	if err := errors.Join(writeError, syncError, closeError); err != nil {
		return err
	}
	directory, err := os.Open(store.Directory)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func (store Store) List(contactID string) ([]Message, error) {
	if !contacts.ValidID(contactID) {
		return nil, errors.New("invalid Relaytor contact ID")
	}
	store.lock()
	defer store.unlock()
	file, err := os.Open(filepath.Join(store.Directory, contactID+".jsonl"))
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
	messages := make([]Message, 0)
	positions := map[string]int{}
	reader := bufio.NewReader(file)
	for {
		line, err := readJournalLine(reader)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		var message Message
		if err := json.Unmarshal(line, &message); err != nil {
			return nil, err
		}
		if message.Direction != "you" && message.Direction != "them" {
			return nil, errors.New("invalid conversation history entry")
		}
		if message.ID != "" {
			key := message.Direction + ":" + message.ID
			if index, ok := positions[key]; ok {
				messages[index] = message
				continue
			}
			positions[key] = len(messages)
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func (store Store) lock() {
	if store.mutex != nil {
		store.mutex.Lock()
	}
}

func (store Store) unlock() {
	if store.mutex != nil {
		store.mutex.Unlock()
	}
}

// Only newline-terminated records are committed. Recover a torn final append.
func truncateIncompleteRecord(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	end := info.Size()
	buffer := make([]byte, 4096)
	for end > 0 {
		start := end - int64(len(buffer))
		if start < 0 {
			start = 0
		}
		chunk := buffer[:end-start]
		if _, err := file.ReadAt(chunk, start); err != nil {
			return err
		}
		if index := bytes.LastIndexByte(chunk, '\n'); index >= 0 {
			if start+int64(index)+1 == info.Size() {
				return nil
			}
			return file.Truncate(start + int64(index) + 1)
		}
		end = start
	}
	if info.Size() == 0 {
		return nil
	}
	return file.Truncate(0)
}

// Most records fit in the buffered reader. Allocate only for longer records.
func readJournalLine(reader *bufio.Reader) ([]byte, error) {
	line, err := reader.ReadSlice('\n')
	if !errors.Is(err, bufio.ErrBufferFull) {
		return line, err
	}
	complete := bytes.Clone(line)
	for errors.Is(err, bufio.ErrBufferFull) {
		line, err = reader.ReadSlice('\n')
		complete = append(complete, line...)
	}
	return complete, err
}
