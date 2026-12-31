// Package app implements the Routor terminal interface.
package app

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/ipelmar/Relaytor/src/relaytor"
	"github.com/ipelmar/Routor/src/internal/contacts"
	"github.com/ipelmar/Routor/src/internal/history"
	"github.com/ipelmar/Routor/src/internal/messaging"
)

const usage = `Usage: routor [-socket PATH] [-data DIR] [-route-hops N] COMMAND

  status                      Show Bettor readiness
  id                          Print your Relaytor contact ID
  contact add NAME ID          Save a contact locally
  contacts                    List saved contacts
  conversations               List saved conversation IDs
  resume                      Resume the saved Relaytor call
  discard-call                Remove the saved call checkpoint
  queue CONTACT TEXT          Save an offline outgoing message
  invite CONTACT FILE          Create a private invite file
  ring CONTACT                 Call a contact through their Bettor inbox
  incoming                     Check for a call in your Bettor inbox
  listen FILE                 Publish an offer and wait for the contact
  join FILE                   Find the offer and connect

Use /quit to close a connected chat.
`

func defaultPaths() (socket, data string) {
	root := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(root) {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".local", "share")
	}
	bettorData := os.Getenv("BETTOR_DATA")
	if bettorData == "" {
		bettorData = filepath.Join(root, "bettor")
	}
	return filepath.Join(bettorData, "control", "circuits.sock"), filepath.Join(root, "routor")
}

func Run(ctx context.Context, args []string, input io.Reader, output, diagnostics io.Writer) error {
	socket, data := defaultPaths()
	flags := flag.NewFlagSet("routor", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	socketPath := flags.String("socket", socket, "Bettor circuit Unix socket")
	dataDirectory := flags.String("data", data, "Routor data directory")
	routeHops := flags.Int("route-hops", defaultRouteHops, "estimated Bettor hops per side in the chat diagram")
	flags.Usage = func() { fmt.Fprint(diagnostics, usage) }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *routeHops < 2 || *routeHops > 8 {
		return errors.New("route-hops must be between 2 and 8")
	}
	args = flags.Args()
	if len(args) == 0 && terminalAttached(input, output) {
		return runDashboard(ctx, *socketPath, *dataDirectory, *routeHops, input, output, diagnostics)
	}
	if len(args) == 0 || args[0] == "help" {
		fmt.Fprint(output, usage)
		return nil
	}
	store := contacts.Store{Directory: filepath.Join(*dataDirectory, "contacts")}
	conversationHistory := history.NewStore(filepath.Join(*dataDirectory, "history"))
	switch args[0] {
	case "discard-call":
		if len(args) != 1 {
			return errors.New("use: routor discard-call")
		}
		return discardChat(chatCheckpoint(conversationHistory))
	case "resume":
		if len(args) != 1 {
			return errors.New("use: routor resume")
		}
		return chat(ctx, *socketPath, "resume", "", conversationHistory, input, output, diagnostics)

	case "conversations":
		peers, err := conversationHistory.Conversations()
		if err != nil {
			return err
		}
		for _, peer := range peers {
			fmt.Fprintln(output, peer)
		}
		return nil
	case "queue":
		if len(args) != 3 {
			return errors.New("use: routor queue CONTACT TEXT")
		}
		peer, err := store.Resolve(args[1])
		if err != nil {
			return err
		}
		message, err := conversationHistory.Queue(peer, args[2])
		if err != nil {
			return err
		}
		fmt.Fprintln(output, "Queued", message.ID)
		return nil

	case "contact":
		if len(args) != 4 || args[1] != "add" {
			return errors.New("use: routor contact add NAME ID")
		}
		if err := store.Add(contacts.Contact{Name: args[2], ID: args[3]}); err != nil {
			return err
		}
		fmt.Fprintf(output, "Saved %s\n", args[2])
		return nil
	case "contacts":
		if len(args) != 1 {
			return errors.New("use: routor contacts")
		}
		entries, err := store.List()
		if err != nil {
			return err
		}
		for _, contact := range entries {
			fmt.Fprintf(output, "%s\t%s\n", contact.Name, contact.ID)
		}
		return nil
	case "status", "id":
		if len(args) != 1 {
			return fmt.Errorf("use: routor %s", args[0])
		}
		status, err := relaytor.NewClient(*socketPath).Status(ctx)
		if err != nil {
			return err
		}
		if args[0] == "id" {
			fmt.Fprintln(output, status.ContactID)
			return nil
		}
		fmt.Fprintf(output, "Contact ID: %s\nRelaytor ready: %t\n", status.ContactID, status.Ready)
		return nil
	case "invite":
		if len(args) != 3 {
			return errors.New("use: routor invite CONTACT FILE")
		}
		contact, err := store.Resolve(args[1])
		if err != nil {
			return err
		}
		contactID, err := relaytor.ParseContactID(contact)
		if err != nil {
			return err
		}
		invite, err := relaytor.NewClient(*socketPath).CreateInvite(ctx, contactID)
		if err != nil {
			return err
		}
		if err := writePrivateFile(args[2], string(invite)); err != nil {
			return err
		}
		fmt.Fprintf(output, "Invite saved to %s\n", args[2])
		return nil
	case "ring":
		if len(args) != 2 {
			return errors.New("use: routor ring CONTACT")
		}
		contact, err := store.Resolve(args[1])
		if err != nil {
			return err
		}
		return chat(ctx, *socketPath, "ring", contact, conversationHistory, input, output, diagnostics)
	case "incoming":
		if len(args) != 1 {
			return errors.New("use: routor incoming")
		}
		lookupContext, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		call, found, err := lookupIncomingCall(lookupContext, relaytor.NewClient(*socketPath), conversationHistory)
		if err != nil {
			return err
		}
		if found {
			fmt.Fprintf(output, "Incoming call from %s\nInvite: %s\n", call.Caller, call.Invite)
			return nil
		}
		fmt.Fprintln(output, "No incoming calls.")
		return nil
	case "listen", "join":
		if len(args) != 2 {
			return fmt.Errorf("use: routor %s FILE", args[0])
		}
		invite, err := readInvite(args[1])
		if err != nil {
			return err
		}
		return chat(ctx, *socketPath, args[0], invite, conversationHistory, input, output, diagnostics)
	default:
		return fmt.Errorf("unknown command %q (run routor help)", args[0])
	}
}

func terminalAttached(input io.Reader, output io.Writer) bool {
	inFile, inputIsFile := input.(*os.File)
	outFile, outputIsFile := output.(*os.File)
	if !inputIsFile || !outputIsFile {
		return false
	}
	inInfo, inErr := inFile.Stat()
	outInfo, outErr := outFile.Stat()
	return inErr == nil && outErr == nil && inInfo.Mode()&os.ModeCharDevice != 0 && outInfo.Mode()&os.ModeCharDevice != 0
}

func readInvite(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 1025))
	if err != nil {
		return "", err
	}
	invite := strings.TrimSpace(string(raw))
	if len(raw) > 1024 {
		return "", errors.New("invalid Relaytor invite file")
	}
	parsed, err := relaytor.ParseInvite(invite)
	if err != nil {
		return "", errors.New("invalid Relaytor invite file")
	}
	return string(parsed), nil
}

func writePrivateFile(path, invite string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := fmt.Fprintln(file, invite)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return errors.Join(writeErr, closeErr)
	}
	return nil
}

// terminalText filters control sequences and directional overrides in text
// received from the contact or a node status event.
func terminalText(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\t' || unicode.Is(unicode.Cf, char) {
			return -1
		}
		return char
	}, text)
}

func chat(parent context.Context, socket, action, value string, conversationHistory history.Store, input io.Reader, output, diagnostics io.Writer) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	client := relaytor.NewClient(socket)
	path := chatCheckpoint(conversationHistory)
	if action != "resume" {
		if err := requireNewChat(path); err != nil {
			return err
		}
	}
	options := chatSessionOptions(path, func(text string) {
		fmt.Fprintln(diagnostics, terminalText(text))
	})
	var session *relaytor.Session
	var err error
	switch action {
	case "resume":
		session, err = client.Resume(ctx, path, options)
	case "ring":
		var contactID relaytor.ContactID
		contactID, err = relaytor.ParseContactID(value)
		if err == nil {
			session, err = client.Call(ctx, contactID, options)
		}
	case "listen", "join":
		var invite relaytor.Invite
		invite, err = relaytor.ParseInvite(value)
		if err == nil && action == "listen" {
			session, err = client.Listen(ctx, invite, options)
		} else if err == nil {
			session, err = acceptInvitation(ctx, client, conversationHistory, invite, options)
		}
	default:
		err = fmt.Errorf("unknown Relaytor session action %q", action)
	}
	if err != nil {
		if parent.Err() != nil {
			return nil
		}
		return err
	}
	defer session.Suspend()
	if err := recordConnectedCall(conversationHistory, string(session.PeerID), action); err != nil {
		fmt.Fprintln(diagnostics, "Couldn't save call history:", err)
	}
	fmt.Fprintf(diagnostics, "Connected to %s. Type a message or /quit.\n", session.PeerID)
	previous, historyError := conversationHistory.List(string(session.PeerID))
	if historyError != nil {
		fmt.Fprintln(diagnostics, "Couldn't load conversation history:", historyError)
	} else {
		for _, message := range previous {
			prefix := "peer> "
			if message.Direction == "you" {
				prefix = "you> "
			}
			fmt.Fprintf(output, "%s%s\n", prefix, terminalText(message.Text))
		}
	}
	return exchangeMessages(ctx, cancel, session, conversationHistory, input, output, diagnostics, previous, action == "resume")
}

func exchangeMessages(ctx context.Context, cancel context.CancelFunc, session *relaytor.Session, conversationHistory history.Store, input io.Reader, output, diagnostics io.Writer, previous []history.Message, resumed bool) error {
	delivery := messaging.Start(ctx, session, string(session.PeerID), conversationHistory, resumed)
	defer delivery.Close()
	inputErrors := make(chan error, 1)
	endCall := make(chan struct{})
	go func() {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 4096), 64<<10)
		for scanner.Scan() {
			text := scanner.Text()
			if text == "/quit" {
				close(endCall)
				return
			}
			if text == "" {
				continue
			}
			if !history.ValidText(text) {
				fmt.Fprintln(diagnostics, "Message must be plain text up to 4096 bytes.")
				continue
			}
			if _, err := conversationHistory.Queue(string(session.PeerID), text); err != nil {
				inputErrors <- err
				return
			}
			delivery.Retry()
		}
		inputErrors <- scanner.Err()
	}()
	display := newChatDisplay(previous, output)
	refresh := func() error {
		messages, err := conversationHistory.List(string(session.PeerID))
		if err != nil {
			return err
		}
		return display(messages)
	}
	for {
		select {
		case <-endCall:
			closeError := session.Close()
			suspendError := session.Suspend()
			discardError := discardChat(chatCheckpoint(conversationHistory))
			cancel()
			return errors.Join(closeError, suspendError, discardError, refresh())
		case err := <-inputErrors:
			return errors.Join(err, refresh())
		case <-ctx.Done():
			return refresh()
		case <-delivery.Done:
			err := delivery.Error()
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return errors.Join(err, refresh())
		case <-delivery.Changes:
			if err := refresh(); err != nil {
				return err
			}
		}
	}
}

func newChatDisplay(previous []history.Message, output io.Writer) func([]history.Message) error {
	seen := make(map[string]string, len(previous))
	for _, message := range previous {
		seen[message.Direction+":"+message.ID] = message.State
	}
	return func(messages []history.Message) error {
		for _, message := range messages {
			key := message.Direction + ":" + message.ID
			state, exists := seen[key]
			if message.ID == "" || (exists && state == message.State) {
				continue
			}
			label := message.Direction
			if label == "them" {
				label = "peer"
			}
			if _, err := fmt.Fprintf(output, "%s> %s [%s]\n", label, terminalText(message.Text), message.State); err != nil {
				return err
			}
			seen[key] = message.State
		}
		return nil
	}
}
