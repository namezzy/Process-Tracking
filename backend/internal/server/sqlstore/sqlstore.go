package sqlstore

import (
    "context"
    "errors"
    "strings"
    "time"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/pgxpool"
    "process-tracking/backend/internal/model"
)

type Store struct {
    pool *pgxpool.Pool
}

func Open(ctx context.Context, dsn string) (*Store, error) {
    pool, err := pgxpool.New(ctx, dsn)
    if err != nil { return nil, err }
    s := &Store{pool: pool}
    if err := s.init(ctx); err != nil { return nil, err }
    return s, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) init(ctx context.Context) error {
        schema := `
CREATE TABLE IF NOT EXISTS process_samples(
  id BIGSERIAL PRIMARY KEY,
  agent_id TEXT NOT NULL,
  ts TIMESTAMPTZ NOT NULL,
  pid INT NOT NULL,
  ppid INT NOT NULL,
  name TEXT,
  cmdline TEXT,
  username TEXT,
  status TEXT,
  cpu_percent DOUBLE PRECISION,
  memory_rss BIGINT,
  memory_percent REAL,
    num_threads INT,
    open_fds INT,
    net_conns INT,
    read_bytes BIGINT,
    write_bytes BIGINT,
    ports_text TEXT
);
CREATE INDEX IF NOT EXISTS idx_samples_agent_pid_ts ON process_samples(agent_id, pid, ts);
CREATE INDEX IF NOT EXISTS idx_samples_agent_ts ON process_samples(agent_id, ts);
CREATE TABLE IF NOT EXISTS alert_rules(
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  process_name TEXT,
  pid INT,
  metric TEXT NOT NULL,
  operator TEXT NOT NULL,
  threshold DOUBLE PRECISION NOT NULL,
  duration_seconds INT NOT NULL,
  enabled BOOLEAN NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS alert_events(
  id BIGSERIAL PRIMARY KEY,
  rule_id TEXT NOT NULL,
  agent_id TEXT NOT NULL,
  pid INT NOT NULL,
  process_name TEXT,
  started_at TIMESTAMPTZ NOT NULL,
  last_seen TIMESTAMPTZ NOT NULL,
  status TEXT NOT NULL,
  metric TEXT NOT NULL,
  value DOUBLE PRECISION NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uniq_alert_event ON alert_events(rule_id, agent_id, pid);
`
    _, err := s.pool.Exec(ctx, schema)
    return err
}

func (s *Store) InsertBatch(ctx context.Context, batch model.ProcessSnapshotBatch) error {
    if len(batch.Samples) == 0 { return nil }
    // Use CopyFrom for efficiency
    rows := make([][]any, 0, len(batch.Samples))
    for _, ps := range batch.Samples {
        var portsText string
        if len(ps.Ports) > 0 {
            parts := make([]string, len(ps.Ports))
            for i, p := range ps.Ports { parts[i] = fmtInt(p) }
            portsText = strings.Join(parts, ",")
        }
        rows = append(rows, []any{ps.AgentID, ps.Timestamp, ps.PID, ps.PPID, ps.Name, ps.Cmdline, ps.Username, ps.Status, ps.CPUPercent, ps.MemoryRSS, ps.MemoryPercent, ps.NumThreads, ps.OpenFDs, ps.NetConns, ps.ReadBytes, ps.WriteBytes, portsText})
    }
    _, err := s.pool.CopyFrom(ctx, pgx.Identifier{"process_samples"}, []string{"agent_id","ts","pid","ppid","name","cmdline","username","status","cpu_percent","memory_rss","memory_percent","num_threads","open_fds","net_conns","read_bytes","write_bytes","ports_text"}, pgx.CopyFromRows(rows))
    return err
}

func (s *Store) LatestSnapshots(ctx context.Context, agentID string) ([]model.ProcessSnapshot, error) {
    var latest time.Time
    err := s.pool.QueryRow(ctx, "SELECT COALESCE(MAX(ts), to_timestamp(0)) FROM process_samples WHERE agent_id=$1", agentID).Scan(&latest)
    if err != nil { return nil, err }
    if latest.IsZero() { return []model.ProcessSnapshot{}, nil }
    rows, err := s.pool.Query(ctx, `SELECT agent_id, ts, pid, ppid, name, cmdline, username, status, cpu_percent, memory_rss, memory_percent, num_threads, open_fds, net_conns, read_bytes, write_bytes, ports_text FROM process_samples WHERE agent_id=$1 AND ts=$2`, agentID, latest)
    if err != nil { return nil, err }
    defer rows.Close()
    var out []model.ProcessSnapshot
    for rows.Next() {
        var ps model.ProcessSnapshot
    var portsText string
    if err := rows.Scan(&ps.AgentID,&ps.Timestamp,&ps.PID,&ps.PPID,&ps.Name,&ps.Cmdline,&ps.Username,&ps.Status,&ps.CPUPercent,&ps.MemoryRSS,&ps.MemoryPercent,&ps.NumThreads,&ps.OpenFDs,&ps.NetConns,&ps.ReadBytes,&ps.WriteBytes,&portsText); err != nil { return nil, err }
    if portsText != "" { ps.Ports = parsePorts(portsText) }
        out = append(out, ps)
    }
    return out, rows.Err()
}

func (s *Store) History(ctx context.Context, agentID string, pid int32, since time.Time) ([]model.ProcessSnapshot, error) {
    rows, err := s.pool.Query(ctx, `SELECT agent_id, ts, pid, ppid, name, cmdline, username, status, cpu_percent, memory_rss, memory_percent, num_threads, open_fds, net_conns, read_bytes, write_bytes, ports_text FROM process_samples WHERE agent_id=$1 AND pid=$2 AND ts>$3 ORDER BY ts ASC`, agentID, pid, since)
    if err != nil { return nil, err }
    defer rows.Close()
    var out []model.ProcessSnapshot
    for rows.Next() {
        var ps model.ProcessSnapshot
    var portsText string
    if err := rows.Scan(&ps.AgentID,&ps.Timestamp,&ps.PID,&ps.PPID,&ps.Name,&ps.Cmdline,&ps.Username,&ps.Status,&ps.CPUPercent,&ps.MemoryRSS,&ps.MemoryPercent,&ps.NumThreads,&ps.OpenFDs,&ps.NetConns,&ps.ReadBytes,&ps.WriteBytes,&portsText); err != nil { return nil, err }
    if portsText != "" { ps.Ports = parsePorts(portsText) }
        out = append(out, ps)
    }
    return out, rows.Err()
}

// Alert Rules CRUD
func (s *Store) ListAlertRules(ctx context.Context) ([]model.AlertRule, error) {
    rows, err := s.pool.Query(ctx, `SELECT id,name,process_name,pid,metric,operator,threshold,duration_seconds,enabled FROM alert_rules ORDER BY created_at ASC`)
    if err != nil { return nil, err }
    defer rows.Close()
    var out []model.AlertRule
    for rows.Next() {
        var r model.AlertRule
        var pidPtr *int32
        var durationSeconds int64
        if err := rows.Scan(&r.ID,&r.Name,&r.ProcessName,&pidPtr,&r.Metric,&r.Operator,&r.Threshold,&durationSeconds,&r.Enabled); err != nil { return nil, err }
        if pidPtr != nil { r.PID = pidPtr }
        r.Duration = time.Duration(durationSeconds) * time.Second
        out = append(out, r)
    }
    return out, rows.Err()
}

func (s *Store) UpsertAlertRule(ctx context.Context, r model.AlertRule) error {
    if r.ID == "" { return errors.New("rule id required") }
    var pid *int32
    if r.PID != nil { pid = r.PID }
    _, err := s.pool.Exec(ctx, `INSERT INTO alert_rules(id,name,process_name,pid,metric,operator,threshold,duration_seconds,enabled) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
    ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, process_name=EXCLUDED.process_name, pid=EXCLUDED.pid, metric=EXCLUDED.metric, operator=EXCLUDED.operator, threshold=EXCLUDED.threshold, duration_seconds=EXCLUDED.duration_seconds, enabled=EXCLUDED.enabled`, r.ID, r.Name, r.ProcessName, pid, r.Metric, r.Operator, r.Threshold, int64(r.Duration/time.Second), r.Enabled)
    return err
}

func (s *Store) DeleteAlertRule(ctx context.Context, id string) error {
    _, err := s.pool.Exec(ctx, `DELETE FROM alert_rules WHERE id=$1`, id)
    return err
}

// Alert Events Upsert
func (s *Store) UpsertAlertEvent(ctx context.Context, ev model.AlertEvent) error {
    _, err := s.pool.Exec(ctx, `INSERT INTO alert_events(rule_id,agent_id,pid,process_name,started_at,last_seen,status,metric,value)
    VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
    ON CONFLICT (rule_id,agent_id,pid) DO UPDATE SET process_name=EXCLUDED.process_name,last_seen=EXCLUDED.last_seen,status=EXCLUDED.status,metric=EXCLUDED.metric,value=EXCLUDED.value`,
        ev.RuleID, ev.AgentID, ev.PID, ev.ProcessName, ev.StartedAt, ev.LastSeen, ev.Status, ev.Metric, ev.Value)
    return err
}

// helpers
func parsePorts(s string) []int {
    parts := strings.Split(s, ",")
    out := make([]int,0,len(parts))
    for _, p := range parts { if p=="" { continue }; if v, err := strconv.Atoi(p); err==nil { out = append(out, v) } }
    return out
}
func fmtInt(i int) string { return strconv.Itoa(i) }

