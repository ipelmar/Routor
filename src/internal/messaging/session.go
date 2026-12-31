// Package messaging provides durable, acknowledged text delivery over an authenticated stream.
package messaging

import (
	"bufio"
	"bytes"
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
	resumed    bool
}

func Start(parent context.Context, connection net.Conn, peer string, store history.Store, resumed ...bool) *Session {
	ctx, cancel := context.WithCancel(parent)
	session := &Session{store: store, peer: peer, connection: connection, ctx: ctx, cancel: cancel, writes: make(chan frame, 64), wake: make(chan struct{}, 1), Changes: make(chan struct{}, 1), Done: make(chan struct{})}
	session.resumed = len(resumed) > 0 && resumed[0]
	go session.run()
	return session
}
func (s *Session) Error() error { s.mutex.Lock(); defer s.mutex.Unlock(); return s.err }

// Close waits until transport and journal activity has stopped.
func (s *Session) Close() {
	s.cancel()
	<-s.Done
}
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
	var transportWorkers sync.WaitGroup
	detached := make(chan struct{})
	context.AfterFunc(s.ctx, func() {
		defer close(detached)
		s.detach()
	})
	failures := make(chan error, 2)
	transportWorkers.Go(func() {
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		for {
			select {
			case <-s.ctx.Done():
				return
			case f := <-s.writes:
				s.connection.SetWriteDeadline(time.Now().Add(30 * time.Second))
				encoded.Reset()
				err := encoder.Encode(f)
				data := encoded.Bytes()
				if err == nil {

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
	})
	ready := make(chan struct{})
	transportWorkers.Go(func() {
		scanner := bufio.NewScanner(s.connection)
		scanner.Buffer(make([]byte, 4096), 32<<10)
		readLine := func(handle func([]byte) error) error {
			if durable, ok := s.connection.(interface {
				ReadLine(int, func([]byte) error) error
			}); ok {
				return durable.ReadLine(16<<10, handle)
			}
			if scanner.Scan() {
				return handle(scanner.Bytes())
			}
			if err := scanner.Err(); err != nil {
				return err
			}
			return io.EOF
		}
		negotiated := s.resumed
		if negotiated {
			close(ready)
		}
		for s.ctx.Err() == nil {
			err := readLine(func(line []byte) error {
				var f frame
				if err := json.Unmarshal(line, &f); err != nil || f.Version != 1 {
					return errors.New("incompatible chat protocol; update Routor on both endpoints")
				}
				if f.Kind == "hello" {
					if !negotiated {
						negotiated = true
						close(ready)
					}
					return nil
				}
				if !negotiated {
					return errors.New("missing chat handshake")
				}
				switch f.Kind {
				case "message":
					if err := s.store.Receive(s.peer, f.ID, f.Text); err != nil {
						return err
					}
					if err := s.send(frame{Version: 1, Kind: "ack", ID: f.ID}); err != nil {
						return err
					}
				case "ack":
					if !history.ValidMessageID(f.ID) {
						return errors.New("invalid acknowledgement")
					}
					if err := s.store.SetState(s.peer, f.ID, "delivered", ""); err != nil {
						return err
					}
					s.Retry()
				default:
					return errors.New("unknown chat frame")
				}
				s.changed()
				return nil
			})
			if err != nil {
				failures <- err
				return
			}
		}
	})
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
	s.cancel()
	<-detached
	transportWorkers.Wait()
	if err != nil {
		if saveErr := s.store.FailPending(s.peer, err.Error()); saveErr != nil {
			if errors.Is(err, io.EOF) {
				err = saveErr
			} else {
				err = errors.Join(err, saveErr)
			}
		}
	}
	s.mutex.Lock()
	s.err = err
	s.mutex.Unlock()
	s.changed()
}

func (s *Session) detach() {
	if checkpoint, ok := s.connection.(interface{ Suspend() error }); ok {
		_ = checkpoint.Suspend()
		return
	}
	_ = s.connection.Close()
}
