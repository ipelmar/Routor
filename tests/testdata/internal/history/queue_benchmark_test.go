package history

import (
	"encoding/base64"
	"testing"
)

func BenchmarkHistoryQueue(b *testing.B) {
	store := NewStore(b.TempDir())
	var identity [32]byte
	identity[0] = 1
	peer := base64.RawURLEncoding.EncodeToString(identity[:])
	for range 1500 {
		if err := store.Append(peer, "them", "existing conversation message"); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for range b.N {
		if _, err := store.Queue(peer, "new queued message"); err != nil {
			b.Fatal(err)
		}
	}
}
