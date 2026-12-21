package users

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPasswordRules(t *testing.T) {
	for _, tc := range []struct {
		name, password string
		ok             bool
	}{
		{"9 characters", "kx7-vq2-z", false},
		{"10 characters", "kx7-vq2-zp", true},
		{"128 characters", strings.Repeat("kx7-", 32), true},
		{"129 characters", strings.Repeat("kx7-", 32) + "z", false},
		{"9 non-Latin characters", strings.Repeat("گ", 9), false},
		{"10 non-Latin characters", strings.Repeat("گ", 10), true},
		{"common", "1234567890", false},
		{"common in another letter case", "BasketBall", false},
	} {
		if problem := passwordProblem(tc.password); (problem == "") != tc.ok {
			t.Errorf("%s: problem = %q", tc.name, problem)
		}
	}
}

func TestHashAndVerify(t *testing.T) {
	h := newHasher()
	first, err := h.hash(t.Context(), goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash = %s", first)
	}
	second, err := h.hash(t.Context(), goodPassword)
	if err != nil || first == second {
		t.Errorf("two hashes of one password are equal (err %v)", err)
	}
	if ok, err := h.verify(t.Context(), first, goodPassword); !ok || err != nil {
		t.Errorf("right password: %v, %v", ok, err)
	}
	if ok, err := h.verify(t.Context(), first, goodPassword+"!"); ok || err != nil {
		t.Errorf("wrong password: %v, %v", ok, err)
	}
	if ok, err := h.verify(t.Context(), h.dummy, goodPassword); ok || err != nil {
		t.Errorf("dummy hash: %v, %v", ok, err)
	}
	if _, err := h.verify(t.Context(), "nonsense", goodPassword); err == nil {
		t.Error("a damaged hash was accepted")
	}
}

func TestAtMostFourHashesAtOnce(t *testing.T) {
	h := newHasher()
	var running, most atomic.Int32
	h.derive = func(_, _ []byte, _, _ uint32, _ uint8, size uint32) []byte {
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
	for range 12 {
		wg.Go(func() {
			if _, err := h.hash(context.Background(), goodPassword); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := most.Load(); got != 4 {
		t.Errorf("%d hashes ran at once, want 4", got)
	}
}

func TestHashStopsWaitingWhenCancelled(t *testing.T) {
	h := newHasher()
	for range cap(h.slots) {
		h.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.hash(ctx, goodPassword); err == nil {
		t.Error("expected an error")
	}
}
