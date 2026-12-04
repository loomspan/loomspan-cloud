package cloudbackend

import (
	"sync"
	"time"
)

type retentionObservation struct {
	Bytes      int64     `json:"bytes"`
	MeasuredAt time.Time `json:"measuredAt"`
}

type retentionUsage struct {
	Engine retentionObservation `json:"engine"`
	Packs  retentionObservation `json:"packs"`
}

type retentionUsageEntry struct {
	historyID string
	usage     retentionUsage
}

type retentionUsageStore struct {
	mu      sync.RWMutex
	entries map[string]retentionUsageEntry
}

func (store *retentionUsageStore) discard(creation retentionCreation) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if entry, exists := store.entries[creation.namespace]; exists && entry.historyID == creation.historyID {
		delete(store.entries, creation.namespace)
	}
}

// record is called while the original active application row is locked.
func (store *retentionUsageStore) record(creation retentionCreation, usage retentionUsage) bool {
	store.mu.Lock()
	defer store.mu.Unlock()
	last, exists := store.entries[creation.namespace]
	if exists && last.historyID == creation.historyID &&
		(usage.Engine.MeasuredAt.Before(last.usage.Engine.MeasuredAt) ||
			usage.Packs.MeasuredAt.Before(last.usage.Packs.MeasuredAt)) {
		return false
	}
	store.entries[creation.namespace] = retentionUsageEntry{creation.historyID, usage}
	return true
}

func (store *retentionUsageStore) get(creation retentionCreation) (retentionUsage, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	entry, exists := store.entries[creation.namespace]
	if !exists || entry.historyID != creation.historyID {
		return retentionUsage{}, false
	}
	return entry.usage, true
}
