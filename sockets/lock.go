package sockets

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// ClusterLock is a short-lived cross-node lock (Redis SET NX with a
// random token). It exists so periodic whole-cluster work — the
// metrics sampler and alert evaluator — runs on exactly one node per
// tick when Redis scaling is on. In single-node mode TryClusterLock
// always succeeds and Release is a no-op.
//
// The lock auto-renews while held, so a slow tick (e.g. several alert
// webhooks timing out) cannot outlive its TTL and let a second node
// start the same tick. If the holder dies, the key expires on its own
// and the next tick proceeds on another node.
type ClusterLock struct {
	hub   *Hub
	key   string
	token string
	stop  chan struct{}
	done  chan struct{}
}

var (
	// releaseLockScript deletes the key only if we still own it.
	releaseLockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0`)
	// renewLockScript extends the TTL only if we still own the key.
	renewLockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
return 0`)
)

// TryClusterLock attempts to take the named lock without blocking.
// ok=false means another node holds it, or Redis is unreachable — in
// both cases the caller must skip the tick rather than risk duplicate
// samples or duplicate alert webhooks. The failure is logged here.
func (h *Hub) TryClusterLock(name string, ttl time.Duration) (lock *ClusterLock, ok bool) {
	if h.cluster == nil {
		return &ClusterLock{hub: h}, true
	}
	if ttl < 5*time.Second {
		ttl = 5 * time.Second
	}
	key := redisPrefix + "lock:" + name
	token := h.cluster.nodeID + "-" + randomHex(8)
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	acquired, err := h.cluster.rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		log.Printf("sockets: cluster lock %s unavailable, skipping tick: %v", name, err)
		return nil, false
	}
	if !acquired {
		return nil, false
	}
	lock = &ClusterLock{
		hub: h, key: key, token: token,
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	go lock.renewLoop(ttl)
	return lock, true
}

func (l *ClusterLock) renewLoop(ttl time.Duration) {
	defer close(l.done)
	interval := ttl / 3
	if interval < time.Second {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), redisOpTimeout)
			err := renewLockScript.Run(ctx, l.hub.cluster.rdb,
				[]string{l.key}, l.token, ttl.Milliseconds()).Err()
			cancel()
			if err != nil {
				log.Printf("sockets: cluster lock %s renew failed: %v", l.key, err)
			}
		}
	}
}

// Release stops renewal and deletes the key if this node still owns
// it. Safe to call on the single-node no-op lock.
func (l *ClusterLock) Release() {
	if l == nil || l.key == "" {
		return
	}
	close(l.stop)
	<-l.done
	ctx, cancel := context.WithTimeout(context.Background(), redisOpTimeout)
	defer cancel()
	if err := releaseLockScript.Run(ctx, l.hub.cluster.rdb,
		[]string{l.key}, l.token).Err(); err != nil {
		log.Printf("sockets: cluster lock %s release failed: %v", l.key, err)
	}
}
