package server_test

import (
    "testing"
    "time"
    svr "process-tracking/backend/internal/server"
    "process-tracking/backend/internal/model"
)

// Test basic alert firing over a 60s window.
func TestAlertEngineEvaluate(t *testing.T) {
    store := svr.NewInMemoryStorage(1000)
    engine := svr.NewAlertEngine(store)
    rule := model.AlertRule{ID: "r1", Name: "High CPU", Metric: "cpu_percent", Operator: ">", Threshold: 50, Duration: time.Minute, Enabled: true}
    engine.AddRule(rule)

    now := time.Now().UTC()
    windowStart := now.Add(-rule.Duration)

    // Create samples every 20s (3 samples) all above threshold; first sample at windowStart+1s to satisfy windowCovered tolerance.
    samples := []model.ProcessSnapshot{}
    for i := 0; i < 3; i++ {
        ts := windowStart.Add(time.Second + time.Duration(i)*20*time.Second)
        samples = append(samples, model.ProcessSnapshot{AgentID: "agent1", Timestamp: ts, PID: 1234, PPID: 1, Name: "testproc", CPUPercent: 60, MemoryPercent: 10})
    }
    store.AddBatch(model.ProcessSnapshotBatch{AgentID: "agent1", Samples: samples, SentAt: now})

    engine.Evaluate(now)
    events := engine.ActiveEvents()
    if len(events) == 0 { t.Fatalf("expected alert event firing, got none") }
    if events[0].RuleID != rule.ID || events[0].PID != 1234 { t.Fatalf("unexpected event: %+v", events[0]) }
    if events[0].Status != "firing" { t.Fatalf("expected status firing, got %s", events[0].Status) }
}
