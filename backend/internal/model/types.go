package model

import "time"

// ProcessSnapshot represents a single process metrics sample.
type ProcessSnapshot struct {
    AgentID      string    `json:"agent_id"`
    Timestamp    time.Time `json:"timestamp"`
    PID          int32     `json:"pid"`
    PPID         int32     `json:"ppid"`
    Name         string    `json:"name"`
    Cmdline      string    `json:"cmdline"`
    Username     string    `json:"username"`
    Status       string    `json:"status"`
    CPUPercent   float64   `json:"cpu_percent"`
    MemoryRSS    uint64    `json:"memory_rss"`
    MemoryPercent float32  `json:"memory_percent"`
    NumThreads   int32     `json:"num_threads"`
    OpenFDs      int32     `json:"open_fds"`
    NetConns     int       `json:"net_conns"`
    ReadBytes    uint64    `json:"read_bytes"`
    WriteBytes   uint64    `json:"write_bytes"`
    Ports        []int     `json:"ports,omitempty"`
}

// ProcessSnapshotBatch is sent by agents to server.
type ProcessSnapshotBatch struct {
    AgentID   string            `json:"agent_id"`
    IntervalS int               `json:"interval_s"`
    Samples   []ProcessSnapshot `json:"samples"`
    SentAt    time.Time         `json:"sent_at"`
}

// AlertRule defines a simple threshold rule.
type AlertRule struct {
    ID          string        `json:"id"`
    Name        string        `json:"name"`
    ProcessName string        `json:"process_name"` // optional filter
    PID         *int32        `json:"pid"`          // optional filter
    Metric      string        `json:"metric"`       // cpu_percent, memory_percent
    Operator    string        `json:"operator"`     // >, <, >=, <=
    Threshold   float64       `json:"threshold"`
    Duration    time.Duration `json:"duration"`
    Enabled     bool          `json:"enabled"`
}

// AlertEvent represents a triggered alert instance.
type AlertEvent struct {
    RuleID    string    `json:"rule_id"`
    RuleName  string    `json:"rule_name"`
    AgentID   string    `json:"agent_id"`
    PID       int32     `json:"pid"`
    ProcessName string  `json:"process_name"`
    StartedAt time.Time `json:"started_at"`
    LastSeen  time.Time `json:"last_seen"`
    Value     float64   `json:"value"`
    Metric    string    `json:"metric"`
    Status    string    `json:"status"` // firing or resolved
}
