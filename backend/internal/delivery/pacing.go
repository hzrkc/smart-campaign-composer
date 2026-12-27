package delivery

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	maxCooldown = time.Minute
	channelGap  = time.Second / 100
	// Longer than the worker's entire claim-to-send context. A crashed
	// worker can delay a channel but cannot leave it locked indefinitely.
	permitTTL = 10 * time.Second
)

var errChannelBusy = errors.New("channel busy")

type Channels struct{ SMS, Email bool }

type Permit struct {
	Cooldown func(context.Context, string) error
	Check    func(context.Context) error
	Release  func()
}

type Pacer struct{ Redis *redis.Client }

func permitKey(channel string) string   { return "composer:dispatch:" + channel }
func cooldownKey(channel string) string { return "composer:cooldown:" + channel }

// This is a pre-claim hint. Acquire and both checks enforce coordination
// even if another worker claims a permit or observes a 429 in the meantime.
func (p Pacer) Available(ctx context.Context) (Channels, error) {
	if p.Redis == nil {
		return Channels{}, errors.New("missing pacing dependency")
	}
	keys, err := p.Redis.MGet(ctx, permitKey("sms"), cooldownKey("sms"), permitKey("email"), cooldownKey("email")).Result()
	if err != nil {
		return Channels{}, err
	}
	return Channels{SMS: keys[0] == nil && keys[1] == nil, Email: keys[2] == nil && keys[3] == nil}, nil
}

var takePermit = redis.NewScript(`
    if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end
    if redis.call('SET', KEYS[1], ARGV[1], 'NX', 'PX', ARGV[2]) then return 1 end
    return 0
`)

// Concurrent late responses can extend a pause but never shorten it.
var extendCooldown = redis.NewScript(`
    if redis.call('PTTL', KEYS[1]) < tonumber(ARGV[1]) then
        redis.call('SET', KEYS[1], '1', 'PX', ARGV[1])
    end
    return 1
`)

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
	key, pause := permitKey(l.Channel), cooldownKey(l.Channel)
	ok, err := takePermit.Run(ctx, p.Redis, []string{key, pause}, l.Token, permitTTL.Milliseconds()).Int()
	if err != nil {
		return Permit{}, err
	}
	if ok != 1 {
		return Permit{}, errChannelBusy
	}
	permit := Permit{
		Cooldown: func(ctx context.Context, retryAfter string) error {
			now := time.Now()
			wait := min(retryFloor(now, retryAfter).Sub(now), maxCooldown)
			if wait <= 0 {
				return nil
			}
			ms := (wait + time.Millisecond - 1) / time.Millisecond
			return extendCooldown.Run(ctx, p.Redis, []string{pause}, int64(ms)).Err()
		},
		Check: func(ctx context.Context) error {
			keys, err := p.Redis.MGet(ctx, key, pause).Result()
			if err != nil {
				return err
			}
			if keys[1] != nil {
				return errChannelBusy
			}
			if keys[0] != l.Token {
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
