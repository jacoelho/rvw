package server

import (
	"sync"
	"time"
)

// presence is the single owner of the close grace (Q-42). A client is there while it holds a connection.
// When the last one ends, one timer is armed; a new connection disarms it; when it fires, gone receives
// once. Each arm or disarm bumps gen, so a callback whose timer was replaced or stopped too late sends
// nothing.
type presence struct {
	first   chan struct{} // closed at the first held connection
	gone    chan struct{} // capacity 1
	timer   *time.Timer
	grace   time.Duration
	held    int
	gen     uint64
	mu      sync.Mutex
	stopped bool
}

func newPresence(grace time.Duration) *presence {
	return &presence{grace: grace, gone: make(chan struct{}, 1), first: make(chan struct{})}
}

// hold records a held connection until release, which the caller calls once.
func (p *presence) hold() (release func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held++
	select {
	case <-p.first:
	default:
		close(p.first)
	}
	p.disarm()
	return p.release
}

func (p *presence) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held--
	if p.held > 0 || p.stopped {
		return
	}
	p.disarm()
	gen := p.gen
	p.timer = time.AfterFunc(p.grace, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.gen != gen || p.stopped {
			return
		}
		select {
		case p.gone <- struct{}{}:
		default:
		}
	})
}

// stop ends presence tracking: a connection that ends later arms no timer.
func (p *presence) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
	p.disarm()
}

// disarm invalidates the armed timer, if any. The caller holds mu.
func (p *presence) disarm() {
	p.gen++
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}
