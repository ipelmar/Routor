# Routor

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Routor is a terminal chat client built on the [Relaytor Go library](https://github.com/ipelmar/Relaytor), which uses a local [Bettor](https://github.com/ipelmar/Bettor) node for its network paths. Save a contact by Relaytor ID, share a private invite, and exchange live messages over encrypted circuits. Relaytor maintains standby paths and recovers the session after route failures.

## Features

- **Relaytor contacts.** Save a stable contact ID under a local nickname.
- **Private invitations.** Share an invite file with a specific contact. Bettor publishes and fetches the encrypted meeting offer through its onion circuits.
- **Offline history viewer.** Select a contact and press **H** to read saved messages without placing a call.
- **Live terminal chat.** Open a two-way session with an authenticated contact. Conversations are saved locally by contact ID and restored when you call again.

## Quick setup

On Linux or WSL, install Go 1.25.7 or newer. Run a current Bettor node locally; Routor's Relaytor library uses its local socket. You also need access to reachable Relaytor-capable relays.

```sh
# Terminal 1: install and start Bettor with its local Relaytor stream API.
cd ~/bettor
git pull
bettor -stop
./scripts/install.sh
bettor
# In the dashboard, turn on mining (M) and visibility (V), then press Q.
```

In Terminal 2, install and run Routor:

```sh
git clone https://github.com/ipelmar/Routor.git
cd Routor
./scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
routor
```

The full-screen interface is organized into **Overview**, **Contacts**, **Calls**, and **Conversations**. Add people and create invites under Contacts; wait for a call or join one under Calls. Use the arrow keys and Enter, or the number keys on the home screen. Press **Q** to quit. The Bettor node keeps running in the background.

Both people run `routor id` and exchange the full contact IDs over a trusted channel. A contact ID is different from a libp2p peer ID. Save the other person's contact ID under Contacts. Select a contact and press **H** to read saved messages without placing a call; use the arrow keys to scroll. The caller selects that contact and presses **R**; the receiver opens Calls → Scan for incoming calls and presses Enter to accept.

To try Routor with five local Docker nodes, including separate Alice and Bob Bettor endpoints, follow the [local demo](examples/local-demo/README.md). Start and stop it with `./examples/local-demo/demo.sh up` and `./examples/local-demo/demo.sh down`.

For scripts or terminals without a full-screen interface, the command line remains available:

```sh
routor status
routor id
routor contact add bob "$BOB_ID"
routor ring bob
routor incoming
```

`routor incoming` checks once and prints a private invite for manual joining. For the interactive accept flow, use the Calls screen. Once connected, each person can type a message and press Enter. Type `/quit` to disconnect. You can draft messages while connecting, and a slow send leaves the interface responsive.

Routor depends on the Relaytor Go module for contact validation, call setup, and raw byte-stream sessions. It does not import Bettor's internal Go packages.

## Developer quick start

```sh
./scripts/test.sh
./scripts/build.sh
```

See the [technical guide](docs/README.md) for starting Bettor, configuring the socket, the API contract, tests, and privacy limits.

## License

MIT. See [LICENSE](LICENSE).

## Reliable messages and offline composition

Update Routor on **both endpoints**: chats now use a versioned message protocol. Existing local history is retained.

Messages are saved before sending and show **pending**, **failed**, or **delivered**. Delivered means the recipient saved the message, not that they read it. Reconnecting retries unconfirmed messages using their original IDs, preventing duplicate history after a lost acknowledgement.

Open **Conversations** to browse saved chats, including people outside Contacts. In a history screen, **M** opens offline composition and **R** calls the contact. Enter queues a message. Queued messages survive closing Routor and are sent on the next connection. Both users must eventually establish a call; there is no remote offline mailbox or background auto-dialer.

```sh
routor queue bob "Send this when we next connect"
routor conversations
routor ring bob
```

### Resume an interrupted call

Routor saves one active call per data directory. Press **Ctrl+S** in chat to suspend it. Open **Calls → Resume saved call** after reopening Routor, or run `routor resume` with the same socket and data settings. If both people restarted, both select Resume. Resume needs the original contact keys and a peer that still has its session state. Esc or `/quit` ends the call. Use **Discard saved call** or `routor discard-call` when you want to start a fresh call instead. Discarding a call keeps conversation history and queued messages.

The private checkpoint contains the call invitation and buffered chat data. Update both endpoints for restart recovery.
