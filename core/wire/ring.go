package wire

import (
	"encoding/json"
	"sort"
)

// Ring limits, the Rust ring's (crates/host-api/src/dispatch/events.rs:13-18).
const (
	// RingCapacity is how many events a ring keeps.
	RingCapacity = 1024
	// MaxPollWaitMS is the longest an events.poll may wait.
	MaxPollWaitMS = 25000
	// MaxPollEvents is the most events one events.poll returns.
	MaxPollEvents = 256
	// DefaultPollEvents is what an events.poll without max returns at most.
	DefaultPollEvents = 64
)

// ring is the event ring events.poll reads, a port of the Rust Ring (crates/host-api/src/dispatch/events.rs:46-158). Sequence numbers only grow. It keeps the newest capacity events; a poll whose after is older than an event already pushed out, or than a loss reported with lost, is told so (dropped). A newer progress of a job replaces its older progress while no poll has returned that one yet. It has no lock of its own: Core guards it.
type ring struct {
	capacity int
	events   []Event
	// lastSeq is the sequence number of the newest event, or of the newest loss marker; 0 before the first.
	lastSeq uint64
	// evictedUpto is the newest sequence number pushed out because the ring was full, or the newest loss marker.
	evictedUpto uint64
	// deliveredUpto is the newest sequence number any poll has returned.
	deliveredUpto uint64
	// progress maps a job to the sequence number of its latest progress event.
	progress map[uint64]uint64
}

func newRing(capacity int) *ring {
	return &ring{capacity: capacity, progress: map[uint64]uint64{}}
}

func (r *ring) push(kind string, job uint64, data json.RawMessage) uint64 {
	for len(r.events) >= r.capacity {
		evicted := r.events[0]
		r.events = r.events[1:]
		// The larger of the two, so pushing out an event older than a loss marker keeps the marker.
		r.evictedUpto = max(r.evictedUpto, evicted.Seq)
		if evicted.Job != 0 && r.progress[evicted.Job] == evicted.Seq {
			delete(r.progress, evicted.Job)
		}
	}
	r.lastSeq++
	r.events = append(r.events, Event{Seq: r.lastSeq, Type: kind, Job: job, Data: data})
	return r.lastSeq
}

// pushProgress pushes a job.progress, first removing the job's previous progress if no poll has returned it yet.
func (r *ring) pushProgress(job uint64, data json.RawMessage) uint64 {
	if previous, ok := r.progress[job]; ok && previous > r.deliveredUpto {
		i := sort.Search(len(r.events), func(i int) bool { return r.events[i].Seq >= previous })
		if i < len(r.events) && r.events[i].Seq == previous {
			r.events = append(r.events[:i:i], r.events[i+1:]...)
		}
	}
	seq := r.push(EventJobProgress, job, data)
	r.progress[job] = seq
	return seq
}

// finish forgets a finished job's progress, so a later progress cannot replace the last one it sent.
func (r *ring) finish(job uint64) {
	delete(r.progress, job)
}

// lost records that events which belong after every event pushed so far never reached the ring, as when the ring this one forwards from dropped them. It uses up one sequence number and marks it as pushed out, so a poll from before it is told dropped exactly as for an eviction, and a poll from it on is not.
func (r *ring) lost() {
	r.lastSeq++
	r.evictedUpto = r.lastSeq
}

// collect returns the events after after, at most limit, or ok false while there is nothing to report yet.
func (r *ring) collect(after uint64, limit int) (Poll, bool) {
	if after > r.lastSeq {
		// A sequence number this ring never issued, such as one from before the process restarted.
		return Poll{Events: []Event{}, Next: r.lastSeq, Dropped: true}, true
	}
	dropped := after < r.evictedUpto
	start := sort.Search(len(r.events), func(i int) bool { return r.events[i].Seq > after })
	end := min(start+limit, len(r.events))
	if start == end && !dropped {
		return Poll{}, false
	}
	events := append([]Event{}, r.events[start:end]...)
	next := r.lastSeq
	if len(events) > 0 {
		next = events[len(events)-1].Seq
	}
	r.deliveredUpto = max(r.deliveredUpto, next)
	return Poll{Events: events, Next: next, Dropped: dropped}, true
}
