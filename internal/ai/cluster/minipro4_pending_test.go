package cluster

import (
	"context"
	"net"
	"testing"
	"time"
)

// TestMinipro4MasterPendingJobsReapedOnTimeout is the regression test for
// the pending-job leak in Master.Search: when a job goroutine timed out
// (or its context was cancelled) the pending entry stayed in the map
// forever if the worker never answered, growing ActiveJobs without bound.
// The goroutine must abandon the entry on timeout. A late result for the
// abandoned job must be a harmless no-op.
func TestMinipro4MasterPendingJobsReapedOnTimeout(t *testing.T) {
	m, err := NewMaster(MasterConfig{ListenAddr: "127.0.0.1:0", Token: "t",
		MaxWorkers: 4, JobTimeout: 80 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	clientEnd, masterEnd := net.Pipe()
	defer clientEnd.Close()
	defer masterEnd.Close()

	// Fake worker: register it, then swallow every frame and never reply.
	workerConn := &Conn{Conn: masterEnd}
	m.mu.Lock()
	m.workers["fake"] = &workerState{id: "fake", conn: workerConn, features: map[string]bool{}, lastSeen: time.Now()}
	m.mu.Unlock()

	jobIDs := make(chan string, 64)
	peerDone := make(chan struct{})
	go func() {
		defer close(peerDone)
		peer := &Conn{Conn: clientEnd}
		for {
			msg, err := peer.Recv()
			if err != nil {
				return
			}
			if msg.Type == "job" {
				jobIDs <- msg.JobID
			}
		}
	}()

	type searchOut struct {
		err error
	}
	out := make(chan searchOut, 1)
	go func() {
		_, err := m.Search(context.Background(),
			"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 1, 50)
		out <- searchOut{err: err}
	}()
	select {
	case res := <-out:
		if res.err != nil {
			t.Fatalf("search: %v", res.err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("search with silent worker did not finish (possible deadlock)")
	}

	if active := m.Status().ActiveJobs; active != 0 {
		t.Fatalf("pending jobs leaked after timeout: ActiveJobs=%d", active)
	}

	// A late result for an abandoned job must not block or resurrect it.
	select {
	case jobID := <-jobIDs:
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.deliverResult("fake", Message{Type: "result", JobID: jobID, BestMove: "e2e4"})
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("late deliverResult blocked")
		}
	default:
		t.Log("no job frame captured; late-result path not exercised")
	}
	if active := m.Status().ActiveJobs; active != 0 {
		t.Fatalf("late result resurrected pending job: ActiveJobs=%d", active)
	}
	_ = peerDone
}
