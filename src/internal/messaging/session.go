// Package messaging provides durable, acknowledged text delivery over an authenticated stream.
package messaging

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/ipelmar/Routor/src/internal/history"
)

type frame struct {
	Version int    `json:"version"`
	Kind    string `json:"kind"`
	ID      string `json:"id,omitempty"`
	Text    string `json:"text,omitempty"`
}
type Session struct {
	store      history.Store
	peer       string
	connection net.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	writes     chan frame
	wake       chan struct{}
	Changes    chan struct{}
	Done       chan struct{}
	mutex      sync.Mutex
	err        error
}

func Start(parent context.Context, connection net.Conn, peer string, store history.Store) *Session {
	ctx, cancel := context.WithCancel(parent)
	session := &Session{store: store, peer: peer, connection: connection, ctx: ctx, cancel: cancel, writes: make(chan frame, 64), wake: make(chan struct{}, 1), Changes: make(chan struct{}, 1), Done: make(chan struct{})}
	go session.run()
	return session
}
func (s *Session) Error() error { s.mutex.Lock(); defer s.mutex.Unlock(); return s.err }
func (s *Session) Close()       { s.cancel() }
func (s *Session) Retry() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Session) changed() {
	select {
	case s.Changes <- struct{}{}:
	default:
	}
}
func (s *Session) send(f frame) error {
	select {
	case s.writes <- f:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}
func (s *Session) run() {
	defer close(s.Done)
	defer s.connection.Close()
	defer s.cancel()
	stop := context.AfterFunc(s.ctx, func() { s.connection.Close() })
	defer stop()
	failures := make(chan error, 2)
	go func() {
		for {
			select {
			case <-s.ctx.Done():
				return
			case f := <-s.writes:
				s.connection.SetWriteDeadline(time.Now().Add(30 * time.Second))
				data, err := json.Marshal(f)
				if err == nil {
					data = append(data, '\n')
					for len(data) > 0 && err == nil {
						var n int
						n, err = s.connection.Write(data)
						data = data[n:]
						if n == 0 && err == nil {
							err = io.ErrShortWrite
						}
					}
				}
				if err != nil {
					failures <- err
					return
				}
			}
		}
	}()
	ready := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(s.connection)
		scanner.Buffer(make([]byte, 4096), 32<<10)
		negotiated := false
		for scanner.Scan() {
			var f frame
			if err := json.Unmarshal(scanner.Bytes(), &f); err != nil || f.Version != 1 {
				failures <- errors.New("incompatible chat protocol; update Routor on both endpoints")
				return
			}
			if !negotiated {
				if f.Kind != "hello" {
					failures <- errors.New("missing chat handshake")
					return
				}
				negotiated = true
				close(ready)
				continue
			}
			var err error
			switch f.Kind {
			case "message":
				err = s.store.Receive(s.peer, f.ID, f.Text)
				if err == nil {
					err = s.send(frame{Version: 1, Kind: "ack", ID: f.ID})
				}
			case "ack":
				if !history.ValidMessageID(f.ID) {
					err = errors.New("invalid acknowledgement")
				} else {
					err = s.store.SetState(s.peer, f.ID, "delivered", "")
				}
			default:
				err = errors.New("unknown chat frame")
			}
			if err != nil {
				failures <- err
				return
			}
			s.changed()
			if f.Kind == "ack" {
				s.Retry()
			}
		}
		err := scanner.Err()
		if err == nil {
			err = io.EOF
		}
		failures <- err
	}()
	s.send(frame{Version: 1, Kind: "hello"})
	handshake := time.NewTimer(15 * time.Second)
	defer handshake.Stop()
	var err error
	select {
	case <-ready:
	case err = <-failures:
	case <-s.ctx.Done():
		err = s.ctx.Err()
	case <-handshake.C:
		err = errors.New("chat handshake timed out; update both endpoints")
	}
	if err == nil {
		var awaitingID string
		var awaitingSince time.Time
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for err == nil {
			messages, loadError := s.store.List(s.peer)
			err = loadError
			for _, message := range messages {
				if err != nil {
					break
				}
				if message.Direction == "you" && message.ID != "" && message.State != "delivered" {
					if awaitingID != message.ID {
						awaitingID = message.ID
						awaitingSince = time.Now()
					}
					if time.Since(awaitingSince) > 90*time.Second {
						err = errors.New("recipient acknowledgement timed out; message saved for retry")
						break
					}

					err = s.store.SetState(s.peer, message.ID, "pending", "")
					if err == nil {
						err = s.send(frame{Version: 1, Kind: "message", ID: message.ID, Text: message.Text})
					}
					break
				}
			}
			s.changed()
			if err != nil {
				break
			}
			select {
			case err = <-failures:
			case <-s.ctx.Done():
				err = s.ctx.Err()
			case <-s.wake:
			case <-ticker.C:
			}
		}
	}
	s.mutex.Lock()
	s.err = err
	s.mutex.Unlock()
	messages, _ := s.store.List(s.peer)
	for _, message := range messages {
		if message.Direction == "you" && message.ID != "" && message.State != "delivered" {
			_ = s.store.SetState(s.peer, message.ID, "failed", err.Error())
		}
	}
	s.changed()
}
