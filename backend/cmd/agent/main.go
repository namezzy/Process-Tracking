package main

import (
    "bytes"
    "context"
    "encoding/json"
    "flag"
    "log"
    "net/http"
    "time"
    "process-tracking/backend/internal/config"
    "process-tracking/backend/internal/collector"
    "process-tracking/backend/internal/model"
)

func main() {
    cfgPath := flag.String("config", "agent.yaml", "agent config path")
    flag.Parse()
    cfg, err := config.LoadAgentConfig(*cfgPath)
    if err != nil { log.Println("using default agent config (could not load)", err) }
    log.Printf("agent %s starting, interval=%s server=%s", cfg.AgentID, cfg.Interval, cfg.ServerURL)
    ticker := time.NewTicker(cfg.Interval)
    ctx := context.Background()
    for range ticker.C {
        snapshots, err := collector.CollectProcesses(ctx, cfg.AgentID)
        if err != nil { log.Println("collect error", err); continue }
        batch := model.ProcessSnapshotBatch{AgentID: cfg.AgentID, IntervalS: int(cfg.Interval.Seconds()), Samples: snapshots, SentAt: time.Now().UTC()}
        sendBatch(cfg.ServerURL, batch)
    }
}

func sendBatch(server string, batch model.ProcessSnapshotBatch) {
    b, _ := json.Marshal(batch)
    url := server + "/api/v1/agents/" + batch.AgentID + "/processes"
    req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
    req.Header.Set("Content-Type", "application/json")
    resp, err := http.DefaultClient.Do(req)
    if err != nil { log.Println("sendBatch error", err); return }
    resp.Body.Close()
}
