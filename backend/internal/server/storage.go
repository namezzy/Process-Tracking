package server

import (
    "sync"
    "time"
    "process-tracking/backend/internal/model"
)

// InMemoryStorage keeps recent snapshots per agent in a ring buffer like structure.
type InMemoryStorage struct {
    mu sync.RWMutex
    // agentID -> slice of snapshots (ordered by time asc)
    data map[string][]model.ProcessSnapshot
    max  int
}

func NewInMemoryStorage(max int) *InMemoryStorage {
    return &InMemoryStorage{data: make(map[string][]model.ProcessSnapshot), max: max}
}

func (s *InMemoryStorage) AddBatch(batch model.ProcessSnapshotBatch) {
    s.mu.Lock()
    defer s.mu.Unlock()
    cur := s.data[batch.AgentID]
    cur = append(cur, batch.Samples...)
    if len(cur) > s.max {
        cur = cur[len(cur)-s.max:]
    }
    s.data[batch.AgentID] = cur
}

func (s *InMemoryStorage) Latest(agentID string) []model.ProcessSnapshot {
    s.mu.RLock(); defer s.mu.RUnlock()
    snapshots := s.data[agentID]
    if len(snapshots) == 0 { return nil }
    // return only most recent timestamps (filter to latest timestamp)
    latestTs := snapshots[len(snapshots)-1].Timestamp
    var out []model.ProcessSnapshot
    for i := len(snapshots)-1; i>=0; i-- {
        if !snapshots[i].Timestamp.Equal(latestTs) { break }
        out = append(out, snapshots[i])
    }
    return out
}

func (s *InMemoryStorage) History(agentID string, pid int32, since time.Time) []model.ProcessSnapshot {
    s.mu.RLock(); defer s.mu.RUnlock()
    snapshots := s.data[agentID]
    var out []model.ProcessSnapshot
    for _, ps := range snapshots {
        if ps.PID == pid && ps.Timestamp.After(since) {
            out = append(out, ps)
        }
    }
    return out
}

func (s *InMemoryStorage) ForEachAgent(fn func(agentID string, snapshots []model.ProcessSnapshot)) {
    s.mu.RLock(); defer s.mu.RUnlock()
    for k, v := range s.data { fn(k, v) }
}
