package shelf

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestQueueDrain(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	q := taskQueue{perform: func(_ context.Context, task Task, _ func(int)) (string, error) {
		switch task.ID {
		case 1:
			close(started)
			<-release
		case 2:
			return "", errors.New("expected failure")
		case 3:
			panic("unexpected adapter failure")
		}
		return task.Name, nil
	}}
	for _, name := range []string{"a", "b", "c", "d"} {
		if _, err := q.submit("npm", "download", name, ""); err != nil {
			t.Fatal(err)
		}
	}
	<-started
	done := q.drain()
	if done != q.drain() {
		t.Fatal("drain should be idempotent")
	}
	select {
	case <-done:
		t.Fatal("reported idle with accepted tasks")
	default:
	}
	if _, err := q.submit("npm", "clean", "", ""); err == nil {
		t.Fatal("accepted task during exit")
	}
	rows := q.snapshot()
	if len(rows) != 4 || rows[0].Status != "running" || rows[1].Status != "queued" {
		t.Fatal(rows)
	}
	rows[0].Name = "modified snapshot"
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("exit blocked")
	}
	rows = q.snapshot()
	if rows[0].Output != "a" || rows[1].Status != "error" || rows[1].Output != "expected failure" || rows[2].Status != "error" || rows[3].Status != "done" {
		t.Fatal(rows)
	}
}

func TestQueueConcurrentSubmission(t *testing.T) {
	const count = 200
	var active, executed atomic.Int32
	q := taskQueue{perform: func(_ context.Context, task Task, _ func(int)) (string, error) {
		if active.Add(1) != 1 {
			t.Error("multiple simultaneous jobs")
		}
		if id := executed.Add(1); int(id) != task.ID {
			t.Errorf("out of order: %d vs %d", id, task.ID)
		}
		active.Add(-1)
		return task.Name, nil
	}}
	var group sync.WaitGroup
	for i := range count {
		group.Go(func() {
			name := fmt.Sprint(i)
			j, err := q.submit("npm", "install", name, "")
			if err != nil {
				t.Error(err)
				return
			}
			_ = q.snapshot()
			<-j.done
			if j.output != name || j.err != nil {
				t.Errorf("unexpected result %s: %v", j.output, j.err)
			}
		})
	}
	group.Wait()
	<-q.drain()
	rows := q.snapshot()
	if executed.Load() != count || len(rows) != 100 || rows[0].ID != 101 || rows[99].ID != 200 {
		t.Fatal("missing results")
	}
}

func TestQueueIdleExit(t *testing.T) {
	q := taskQueue{}
	if _, err := q.submit("npm", "unknown", "x", ""); err == nil {
		t.Fatal("unexpected action accepted")
	}
	select {
	case <-q.drain():
	default:
		t.Fatal("no work should exit immediately")
	}
}

func TestQueueCancelAndDrain(t *testing.T) {
	started, interrupted, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	q := taskQueue{perform: func(ctx context.Context, task Task, report func(int)) (string, error) {
		if task.ID == 1 {
			report(45)
			close(started)
			<-ctx.Done()
			report(90) // A late write from the interrupted process must not overwrite progress.
			close(interrupted)
			<-release
			return "", fmt.Errorf("interrupted: %w", ctx.Err())
		}
		if task.ID == 2 {
			t.Error("withdrawn job executed")
		}
		return "finished", ctx.Err()
	}}
	first, _ := q.submit("npm", "install", "one", "")
	second, _ := q.submit("npm", "download", "two", "")
	third, _ := q.submit("npm", "clean", "", "")
	<-started
	done := q.drain()
	if q.cancel(first.task.ID, "queued") == nil || q.cancel(second.task.ID, "running") == nil {
		t.Fatal("stale action accepted")
	}
	if err := q.cancel(second.task.ID, "queued"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-second.done:
		if !errors.Is(second.err, context.Canceled) {
			t.Fatal(second.err)
		}
	default:
		t.Fatal("withdrawal did not release waiters")
	}
	if err := q.cancel(first.task.ID, "running"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-interrupted:
	case <-time.After(time.Second):
		t.Fatal("cancel not propagated")
	}
	if q.cancel(first.task.ID, "running") == nil {
		t.Fatal("duplicate interrupt accepted")
	}
	rows := q.snapshot()
	if len(rows) != 3 || rows[0].Status != "stopping" || rows[0].Progress != 45 || rows[1].Status != "cancelled" || rows[1].Progress != -1 || rows[2].Status != "queued" {
		t.Fatal(rows)
	}
	select {
	case <-done:
		t.Fatal("shutdown before subprocess exit")
	default:
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("drain blocked")
	}
	rows = q.snapshot()
	if !errors.Is(first.err, context.Canceled) || rows[0].Status != "cancelled" || rows[2].Status != "done" || rows[2].Progress != 100 || third.output != "finished" {
		t.Fatal(rows)
	}
}

func TestQueueConcurrentCancel(t *testing.T) {
	const count = 60
	started := make(chan struct{})
	q := taskQueue{perform: func(ctx context.Context, task Task, report func(int)) (string, error) {
		if task.ID != 1 {
			t.Error("queued job unexpectedly executed")
		}
		report(100)
		close(started)
		<-ctx.Done()
		// An operation which has already succeeded shouldn't be reported as cancelled.
		return "ok", nil
	}}
	_, _ = q.submit("mise", "download", "java", "")
	<-started
	if q.snapshot()[0].Progress != 99 {
		t.Fatal("progress reached 100 before completion")
	}
	var group sync.WaitGroup
	var withdrawn atomic.Int32
	for range count {
		j, _ := q.submit("npm", "install", "package", "")
		for range 2 {
			group.Go(func() {
				if q.cancel(j.task.ID, "queued") == nil {
					withdrawn.Add(1)
				}
				_ = q.snapshot()
			})
		}
	}
	group.Wait()
	if withdrawn.Load() != count {
		t.Fatal(withdrawn.Load())
	}
	if err := q.cancel(1, "running"); err != nil {
		t.Fatal(err)
	}
	<-q.drain()
	if rows := q.snapshot(); len(rows) != count+1 || rows[0].Status != "done" || rows[0].Progress != 100 {
		t.Fatal(rows)
	}
}
