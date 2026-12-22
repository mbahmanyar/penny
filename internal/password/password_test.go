package password

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const goodPassword = "plain words for tests"

func TestHashAndVerify(t *testing.T) {
	h := NewHasher(4)
	first, err := h.Hash(t.Context(), goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash = %s", first)
	}
	second, err := h.Hash(t.Context(), goodPassword)
	if err != nil || first == second {
		t.Errorf("two hashes of one password are equal (err %v)", err)
	}
	if ok, err := h.Verify(t.Context(), first, goodPassword); !ok || err != nil {
		t.Errorf("right password: %v, %v", ok, err)
	}
	if ok, err := h.Verify(t.Context(), first, goodPassword+"!"); ok || err != nil {
		t.Errorf("wrong password: %v, %v", ok, err)
	}
	if ok, err := h.Verify(t.Context(), h.Dummy, goodPassword); ok || err != nil {
		t.Errorf("dummy hash: %v, %v", ok, err)
	}
	if _, err := h.Verify(t.Context(), "nonsense", goodPassword); err == nil {
		t.Error("a damaged hash was accepted")
	}
}

func TestAtMostSlotsHashesAtOnce(t *testing.T) {
	for _, slots := range []int{2, 4} {
		h := NewHasher(slots)
		var running, most atomic.Int32
		h.Derive = func(_, _ []byte, _, _ uint32, _ uint8, size uint32) []byte {
			n := running.Add(1)
			defer running.Add(-1)
			for {
				old := most.Load()
				if n <= old || most.CompareAndSwap(old, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			return make([]byte, size)
		}
		var wg sync.WaitGroup
		for range 3 * slots {
			wg.Go(func() {
				if _, err := h.Hash(context.Background(), goodPassword); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if got := most.Load(); got != int32(slots) {
			t.Errorf("%d hashes ran at once, want %d", got, slots)
		}
	}
}

func TestHashStopsWaitingWhenCancelled(t *testing.T) {
	h := NewHasher(1)
	h.slots <- struct{}{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.Hash(ctx, goodPassword); err == nil {
		t.Error("expected an error")
	}
}
