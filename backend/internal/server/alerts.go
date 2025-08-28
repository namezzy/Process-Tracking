package server

import (
    "context"
    "fmt"
    "sync"
    "time"
    "process-tracking/backend/internal/model"
)

type AlertEngine struct {
    store *InMemoryStorage
    rulesMu sync.RWMutex
    rules []model.AlertRule
    eventsMu sync.RWMutex
    events map[string]*model.AlertEvent // key ruleID|agent|pid
    persister interface { UpsertAlertEvent(context.Context, model.AlertEvent) error }
}

func NewAlertEngine(store *InMemoryStorage) *AlertEngine {
    return &AlertEngine{store: store, events: make(map[string]*model.AlertEvent)}
}

func (e *AlertEngine) WithPersister(p interface { UpsertAlertEvent(context.Context, model.AlertEvent) error }) *AlertEngine { e.persister = p; return e }

func (e *AlertEngine) AddRule(r model.AlertRule) {
    e.rulesMu.Lock(); defer e.rulesMu.Unlock()
    e.rules = append(e.rules, r)
}

// UpsertRule replaces existing rule with same ID or adds new
func (e *AlertEngine) UpsertRule(r model.AlertRule) {
    e.rulesMu.Lock(); defer e.rulesMu.Unlock()
    for i, existing := range e.rules {
        if existing.ID == r.ID { e.rules[i] = r; return }
    }
    e.rules = append(e.rules, r)
}

func (e *AlertEngine) DeleteRule(id string) {
    e.rulesMu.Lock(); defer e.rulesMu.Unlock()
    out := e.rules[:0]
    for _, r := range e.rules { if r.ID != id { out = append(out, r) } }
    e.rules = out
}

func (e *AlertEngine) ListRules() []model.AlertRule {
    e.rulesMu.RLock(); defer e.rulesMu.RUnlock()
    out := make([]model.AlertRule, len(e.rules))
    copy(out, e.rules)
    return out
}

func (e *AlertEngine) ActiveEvents() []model.AlertEvent {
    e.eventsMu.RLock(); defer e.eventsMu.RUnlock()
    out := make([]model.AlertEvent, 0, len(e.events))
    for _, ev := range e.events { if ev.Status == "firing" { out = append(out, *ev) } }
    return out
}

func (e *AlertEngine) Evaluate(now time.Time) {
    rules := e.ListRules()
    var toPersist []model.AlertEvent
    for _, r := range rules {
        if !r.Enabled { continue }
        e.store.ForEachAgent(func(agentID string, snapshots []model.ProcessSnapshot){
            // map pid -> slice of snapshots within window
            windowStart := now.Add(-r.Duration)
            latest := filterSnapshots(snapshots, windowStart, r)
            for pid, arr := range latest {
                if len(arr) == 0 { continue }
                // Evaluate: all snapshots in window satisfy condition
                if windowCovered(arr, windowStart) && evaluateMetric(arr, r) {
                    key := alertKey(r.ID, agentID, pid)
                    e.eventsMu.Lock()
                    ev, ok := e.events[key]
                    val := metricValue(arr[len(arr)-1], r.Metric)
                    if !ok {
                        e.events[key] = &model.AlertEvent{RuleID: r.ID, RuleName: r.Name, AgentID: agentID, PID: pid, ProcessName: arr[len(arr)-1].Name, StartedAt: now, LastSeen: now, Value: val, Metric: r.Metric, Status: "firing"}
                        toPersist = append(toPersist, *e.events[key])
                    } else {
                        ev.LastSeen = now; ev.Value = val; ev.Status = "firing"; ev.ProcessName = arr[len(arr)-1].Name
                        toPersist = append(toPersist, *ev)
                    }
                    e.eventsMu.Unlock()
                } else {
                    key := alertKey(r.ID, agentID, pid)
                    e.eventsMu.Lock()
                    if ev, ok := e.events[key]; ok && ev.Status == "firing" {
                        ev.Status = "resolved"
                        ev.LastSeen = now
                        toPersist = append(toPersist, *ev)
                    }
                    e.eventsMu.Unlock()
                }
            }
        })
    }
    if e.persister != nil && len(toPersist) > 0 {
        ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
        defer cancel()
        for _, ev := range toPersist { _ = e.persister.UpsertAlertEvent(ctx, ev) }
    }
}

func alertKey(ruleID string, agentID string, pid int32) string { return ruleID+"|"+agentID+"|"+fmtPID(pid) }

func fmtPID(pid int32) string { return fmt.Sprintf("%d", pid) }

func filterSnapshots(snaps []model.ProcessSnapshot, since time.Time, r model.AlertRule) map[int32][]model.ProcessSnapshot {
    out := map[int32][]model.ProcessSnapshot{}
    for _, s := range snaps {
        if s.Timestamp.Before(since) { continue }
        if r.ProcessName != "" && s.Name != r.ProcessName { continue }
        if r.PID != nil && s.PID != *r.PID { continue }
        out[s.PID] = append(out[s.PID], s)
    }
    return out
}

func windowCovered(arr []model.ProcessSnapshot, windowStart time.Time) bool {
    if len(arr) == 0 { return false }
    // naive: require first sample after windowStart and last within now (provided externally)
    return arr[0].Timestamp.Before(windowStart.Add(2*time.Second)) // tolerance
}

func evaluateMetric(arr []model.ProcessSnapshot, r model.AlertRule) bool {
    for _, s := range arr {
        v := metricValue(s, r.Metric)
        if !compare(v, r.Operator, r.Threshold) { return false }
    }
    return true
}

func metricValue(s model.ProcessSnapshot, metric string) float64 {
    switch metric {
    case "cpu_percent": return s.CPUPercent
    case "memory_percent": return float64(s.MemoryPercent)
    default: return 0
    }
}

func compare(a float64, op string, b float64) bool {
    switch op {
    case ">": return a > b
    case ">=": return a >= b
    case "<": return a < b
    case "<=": return a <= b
    case "==": return a == b
    default: return false
    }
}
