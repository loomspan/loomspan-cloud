package live

import (
	"crypto/rand"
	"encoding/binary"
	"strconv"
	"time"
)

// Window shares the standalone ring and subscriber accounting without owning
// an upstream worker. Its Cloud cursors start at a private random position.
type Window struct {
	*Service
}

type windowPositions struct {
	id          string
	startCursor string
	position    uint64
	gaps        []UpstreamGap
}

const maxUpstreamGaps = 16

func NewWindow(connected bool) *Window {
	var entropy [8]byte
	rand.Read(entropy[:])
	position := (binary.BigEndian.Uint64(entropy[:]) & ((1 << 62) - 1)) + 1
	cursor := strconv.FormatUint(position, 10)
	id := rand.Text()
	now := time.Now().UTC()
	return &Window{&Service{
		now:             time.Now,
		seenCursors:     make(map[string][]byte),
		sessionCoverage: make(map[string]sessionCoverage),
		subscriptions:   make(map[*subscription]struct{}),
		window:          &windowPositions{id: id, startCursor: cursor, position: position},
		interval:        &interval{id: id, instanceID: id, observedAt: now},
		connection:      ConnectionFact{Connected: connected, At: now},
	}}
}

func (window *Window) ID() string { return window.window.id }

func (window *Window) Publish(activity Activity) {
	window.mu.Lock()
	defer window.mu.Unlock()
	activity.InstanceID = window.window.id
	activity.Cursor = strconv.FormatUint(window.window.position+1, 10)
	if accepted, _ := window.acceptActivity(activity); accepted {
		window.window.position++
		window.publishActivityLocked(activity)
	}
}

// ClearReplay drops data for the previous application creation while opened
// relays keep their subscriptions and continue at the same cursor sequence.
func (window *Window) ClearReplay() {
	window.mu.Lock()
	defer window.mu.Unlock()
	clear(window.activities)
	window.activities = window.activities[:0]
	window.ringBytes = 0
	clear(window.seenCursors)
	clear(window.sessionCoverage)
	window.globalEvictedThroughCursor = ""
	window.window.startCursor = window.checkpointLocked()
	window.window.gaps = nil
	window.interval.firstCursor = ""
	window.interval.lastCursor = ""
	window.interval.observedAt = window.now().UTC()
	window.connection.Gap = nil
}

func (window *Window) SetUpstreamConnected(connected bool) {
	window.mu.Lock()
	defer window.mu.Unlock()
	if window.connection.Connected == connected {
		return
	}
	now := window.now().UTC()
	fact := ConnectionFact{Connected: connected, At: now}
	positions := window.window
	if !connected {
		fact.Reason = "upstream_unavailable"
		gap := UpstreamGap{AfterCursor: window.checkpointLocked(), UnavailableAt: now}
		if len(positions.gaps) == maxUpstreamGaps {
			positions.gaps = positions.gaps[1:]
		}
		positions.gaps = append(positions.gaps, gap)
		fact.Gap = &gap
	} else if len(positions.gaps) > 0 {
		fact.Reason = "upstream_resumed"
		last := len(positions.gaps) - 1
		gap := positions.gaps[last]
		gap.ResumedAt = &now
		positions.gaps[last] = gap
		fact.Gap = &gap
	}
	window.connection = fact
	for sub := range window.subscriptions {
		if len(sub.lifecycleCh) >= cap(sub.lifecycleCh)-1 {
			window.overflowSubscriberLocked(sub)
		} else {
			window.enqueueLifecycleLocked(sub, LifecycleEvent{Kind: LifecycleConnectionChanged, Connection: &fact}, false)
		}
	}
}

func (window *Window) HasSubscribers() bool {
	window.mu.Lock()
	defer window.mu.Unlock()
	return len(window.subscriptions) > 0
}

func (service *Service) checkpointLocked() string {
	return strconv.FormatUint(service.window.position, 10)
}

func (service *Service) windowCursorRetainedLocked(cursor string) bool {
	if cursor == service.window.startCursor {
		return service.globalEvictedThroughCursor == ""
	}
	position, err := strconv.ParseUint(cursor, 10, 64)
	if err != nil || strconv.FormatUint(position, 10) != cursor {
		return false
	}
	return position > service.window.position-uint64(len(service.activities)) && position <= service.window.position
}
