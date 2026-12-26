package generation

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMockDelayHonorsCancellation(t *testing.T) {
	p := WithMockDelay(mock{}, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	err := p.Stream(ctx, "Ankara için hatırlatma gönder.", nil, func(string) error {
		calls++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("got %d parts, error %v", calls, err)
	}
	claude, _ := NewProvider("claude", "test-only", "")
	if WithMockDelay(claude, time.Second) != claude {
		t.Fatal("delay changed the Claude provider")
	}
}
