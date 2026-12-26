package server

import (
	"testing"
	"time"
)

func TestPresenceStopIsTerminal(t *testing.T) {
	t.Parallel()
	p := newPresence(time.Millisecond)
	release := p.hold()
	p.stop()
	release()
	p.mu.Lock()
	armed := p.timer != nil
	p.mu.Unlock()
	if armed {
		t.Error("a connection that ended after stop armed the grace timer")
	}
	select {
	case <-p.gone:
		t.Error("a connection that ended after stop ended the session")
	case <-time.After(50 * time.Millisecond):
	}
}
