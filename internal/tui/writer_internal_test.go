package tui

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestWritesRunOneAtATimeInOrder(t *testing.T) {
	t.Parallel()
	var got []int
	w := writer{ctx: t.Context()}
	send := func(n int) func(context.Context) tea.Msg {
		return func(context.Context) tea.Msg {
			got = append(got, n)
			return n
		}
	}
	first, _ := w.add(send(1))
	for n := 2; n <= 3; n++ {
		if cmd, ok := w.add(send(n)); cmd != nil || !ok {
			t.Fatalf("write %d started before the first one ended", n)
		}
	}
	for cmd := first; cmd != nil; cmd = w.next() {
		cmd()
	}
	if want := []int{1, 2, 3}; !slices.Equal(got, want) {
		t.Errorf("writes ran as %v, want %v", got, want)
	}
}

func TestTooManyWritesAreRefused(t *testing.T) {
	t.Parallel()
	w := writer{ctx: t.Context()}
	send := func(context.Context) tea.Msg { return nil }
	w.add(send)
	for range maxWrites {
		if _, ok := w.add(send); !ok {
			t.Fatal("a write was refused before the limit")
		}
	}
	if _, ok := w.add(send); ok {
		t.Error("a write over the limit was accepted")
	}
}

func TestFinishRunsEachPendingWriteOnce(t *testing.T) {
	t.Parallel()
	for _, begun := range []bool{false, true} {
		ran := [2]int{}
		w := writer{ctx: t.Context()}
		send := func(i int) func(context.Context) tea.Msg {
			return func(context.Context) tea.Msg {
				ran[i]++
				return nil
			}
		}
		cmd, _ := w.add(send(0))
		w.add(send(1))
		if begun {
			cmd()
		}
		w.finish(time.Minute, func() {})
		if want := [2]int{1, 1}; ran != want {
			t.Errorf("begun %v: writes ran %v times, want %v", begun, ran, want)
		}
	}
}

func TestFinishGivesUpAtItsLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		w := writer{ctx: ctx}
		w.add(func(ctx context.Context) tea.Msg {
			<-ctx.Done()
			return nil
		})
		began := time.Now()
		w.finish(saveLimit, cancel)
		if took := time.Since(began); took != saveLimit {
			t.Errorf("finish took %v with a server that does not answer, want %v", took, saveLimit)
		}
	})
}
