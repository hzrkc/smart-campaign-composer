package delivery

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	channelGap = time.Second / 100
	// Longer than the worker's entire claim-to-send context. A crashed
	// worker can delay a channel but cannot leave it locked indefinitely.
	permitTTL = 10 * time.Second
)

type Permit struct {
	Check   func(context.Context) error
	Release func()
}

type Pacer struct{ Redis *redis.Client }

// A late callback must never remove a replacement worker's permit.
var releasePermit = redis.NewScript(`
    if redis.call('GET', KEYS[1]) == ARGV[1] then
        return redis.call('DEL', KEYS[1])
    end
    return 0
`)

// Acquire has no token bucket or future slots. Only the current owner waits
// out the gap, even on an empty Redis instance. The previous owner releases
// only after the provider starts reading the request or the call ends.
func (p Pacer) Acquire(ctx context.Context, l Lease) (Permit, error) {
	if p.Redis == nil || l.Token == "" || (l.Channel != "sms" && l.Channel != "email") {
		return Permit{}, errors.New("invalid pacing dependency or lease")
	}
	key := "composer:dispatch:" + l.Channel
	for {
		ok, err := p.Redis.SetNX(ctx, key, l.Token, permitTTL).Result()
		if err != nil {
			return Permit{}, err
		}
		if ok {
			break
		}
		select {
		case <-ctx.Done():
			return Permit{}, ctx.Err()
		case <-time.After(channelGap / 2):
		}
	}
	permit := Permit{
		Check: func(ctx context.Context) error {
			owner, err := p.Redis.Get(ctx, key).Result()
			if err != nil {
				return err
			}
			if owner != l.Token {
				return errors.New("channel permit lost")
			}
			return nil
		},
		Release: sync.OnceFunc(func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			// If Redis is down the key expires. Never fall back to local pacing.
			_ = releasePermit.Run(cleanup, p.Redis, []string{key}, l.Token).Err()
		}),
	}
	select {
	case <-ctx.Done():
		permit.Release()
		return Permit{}, ctx.Err()
	case <-time.After(channelGap):
		return permit, nil
	}
}
