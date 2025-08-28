package server

import (
    "context"
    "encoding/json"
    "log"
    "net/http"
    "sort"
    "strconv"
    "time"
    "github.com/go-chi/chi/v5"
    "github.com/prometheus/client_golang/prometheus"
    promhttp "github.com/prometheus/client_golang/prometheus/promhttp"
    "process-tracking/backend/internal/model"
)

type API struct {
    store *InMemoryStorage
    alerts *AlertEngine
    uploaded prometheus.Counter
    sql interface{ // optional
        InsertBatch(context.Context, model.ProcessSnapshotBatch) error
        LatestSnapshots(context.Context, string) ([]model.ProcessSnapshot, error)
        History(context.Context, string, int32, time.Time) ([]model.ProcessSnapshot, error)
        ListAlertRules(context.Context) ([]model.AlertRule, error)
        UpsertAlertRule(context.Context, model.AlertRule) error
        DeleteAlertRule(context.Context, string) error
    }
}

func NewAPI(store *InMemoryStorage, alerts *AlertEngine) *API {
    uploaded := prometheus.NewCounter(prometheus.CounterOpts{Name: "process_snapshots_uploaded_total", Help: "Total uploaded process snapshots"})
    prometheus.MustRegister(uploaded)
    return &API{store: store, alerts: alerts, uploaded: uploaded}
}

func (a *API) WithSQL(sql interface{ InsertBatch(context.Context, model.ProcessSnapshotBatch) error; LatestSnapshots(context.Context, string) ([]model.ProcessSnapshot, error); History(context.Context, string, int32, time.Time) ([]model.ProcessSnapshot, error); ListAlertRules(context.Context) ([]model.AlertRule, error); UpsertAlertRule(context.Context, model.AlertRule) error; DeleteAlertRule(context.Context, string) error }) *API {
    a.sql = sql; return a
}

func (a *API) Router() http.Handler {
    r := chi.NewRouter()
    r.Post("/api/v1/agents/{agentID}/processes", a.postBatch)
    r.Get("/api/v1/processes", a.getProcesses)
    r.Get("/api/v1/processes/tree", a.getProcessTree)
    r.Get("/api/v1/processes/{pid}/history", a.getHistory)
    r.Get("/api/v1/processes/{pid}/series", a.getSeries)
    r.Get("/api/v1/alerts", a.getAlerts)
    r.Get("/api/v1/alert-rules", a.listAlertRules)
    r.Post("/api/v1/alert-rules", a.upsertAlertRule)
    r.Put("/api/v1/alert-rules/{id}", a.upsertAlertRule)
    r.Delete("/api/v1/alert-rules/{id}", a.deleteAlertRule)
    r.Get("/metrics", promhttp.Handler().ServeHTTP)
    return r
}

func (a *API) postBatch(w http.ResponseWriter, r *http.Request) {
    agentID := chi.URLParam(r, "agentID")
    var batch model.ProcessSnapshotBatch
    if err := json.NewDecoder(r.Body).Decode(&batch); err != nil { http.Error(w, err.Error(), 400); return }
    if batch.AgentID == "" { batch.AgentID = agentID }
    if batch.Samples == nil { batch.Samples = []model.ProcessSnapshot{} }
    a.store.AddBatch(batch)
    if a.sql != nil { go a.sql.InsertBatch(r.Context(), batch) }
    a.uploaded.Add(float64(len(batch.Samples)))
    w.WriteHeader(202)
}

func (a *API) getProcesses(w http.ResponseWriter, r *http.Request) {
    agentID := r.URL.Query().Get("agent_id")
    if agentID == "" { http.Error(w, "agent_id required", 400); return }
    q := r.URL.Query()
    nameFilter := q.Get("name")
    pidStr := q.Get("pid")
    statusFilter := q.Get("status")
    cpuGTStr := q.Get("cpu_gt")
    memGTStr := q.Get("mem_gt")
    portStr := q.Get("port")
    var cpuGT, memGT float64
    if cpuGTStr != "" { cpuGT, _ = strconv.ParseFloat(cpuGTStr, 64) }
    if memGTStr != "" { memGT, _ = strconv.ParseFloat(memGTStr, 64) }
    var portFilter int
    if portStr != "" { portFilter, _ = strconv.Atoi(portStr) }
    snapshots := a.store.Latest(agentID)
    if a.sql != nil {
        if dbSnaps, err := a.sql.LatestSnapshots(r.Context(), agentID); err == nil && len(dbSnaps) > 0 { snapshots = dbSnaps }
    }
    var out []model.ProcessSnapshot
    for _, s := range snapshots {
        if nameFilter != "" && s.Name != nameFilter { continue }
        if pidStr != "" { pid, _ := strconv.Atoi(pidStr); if int(s.PID) != pid { continue } }
        if statusFilter != "" && s.Status != statusFilter { continue }
        if cpuGTStr != "" && s.CPUPercent <= cpuGT { continue }
        if memGTStr != "" && float64(s.MemoryPercent) <= memGT { continue }
        if portStr != "" {
            found := false
            for _, p := range s.Ports { if p == portFilter { found = true; break } }
            if !found { continue }
        }
        out = append(out, s)
    }
    writeJSON(w, out)
}

func (a *API) getHistory(w http.ResponseWriter, r *http.Request) {
    agentID := r.URL.Query().Get("agent_id")
    if agentID == "" { http.Error(w, "agent_id required", 400); return }
    pidStr := chi.URLParam(r, "pid")
    pidI, _ := strconv.Atoi(pidStr)
    minutesStr := r.URL.Query().Get("minutes")
    minutes := 10
    if minutesStr != "" { if m, err := strconv.Atoi(minutesStr); err==nil { minutes = m } }
    since := time.Now().Add(-time.Duration(minutes)*time.Minute)
    hist := a.store.History(agentID, int32(pidI), since)
    if a.sql != nil {
        if dbHist, err := a.sql.History(r.Context(), agentID, int32(pidI), since); err == nil { hist = dbHist }
    }
    writeJSON(w, hist)
}

func (a *API) getAlerts(w http.ResponseWriter, r *http.Request) {
    events := a.alerts.ActiveEvents()
    writeJSON(w, events)
}

// Alert Rules CRUD
func (a *API) listAlertRules(w http.ResponseWriter, r *http.Request) {
    if a.sql == nil { writeJSON(w, a.alerts.ListRules()); return }
    rules, err := a.sql.ListAlertRules(r.Context())
    if err != nil { http.Error(w, err.Error(), 500); return }
    writeJSON(w, rules)
}

func (a *API) upsertAlertRule(w http.ResponseWriter, r *http.Request) {
    if a.sql == nil { http.Error(w, "persistence disabled", 400); return }
    var rule model.AlertRule
    if err := json.NewDecoder(r.Body).Decode(&rule); err != nil { http.Error(w, err.Error(), 400); return }
    if id := chi.URLParam(r, "id"); id != "" { rule.ID = id }
    if rule.ID == "" { http.Error(w, "id required", 400); return }
    if rule.Duration == 0 { rule.Duration = time.Minute }
    if err := a.sql.UpsertAlertRule(r.Context(), rule); err != nil { http.Error(w, err.Error(), 500); return }
    a.alerts.UpsertRule(rule)
    w.WriteHeader(204)
}

func (a *API) deleteAlertRule(w http.ResponseWriter, r *http.Request) {
    if a.sql == nil { http.Error(w, "persistence disabled", 400); return }
    id := chi.URLParam(r, "id")
    if id == "" { http.Error(w, "id required", 400); return }
    if err := a.sql.DeleteAlertRule(r.Context(), id); err != nil { http.Error(w, err.Error(), 500); return }
    a.alerts.DeleteRule(id)
    w.WriteHeader(204)
}

// Process Tree
type ProcessNode struct {
    PID int32 `json:"pid"`
    PPID int32 `json:"ppid"`
    Name string `json:"name"`
    CPU float64 `json:"cpu_percent"`
    Mem float32 `json:"memory_percent"`
    Children []ProcessNode `json:"children"`
}

func (a *API) getProcessTree(w http.ResponseWriter, r *http.Request) {
    agentID := r.URL.Query().Get("agent_id")
    if agentID == "" { http.Error(w, "agent_id required", 400); return }
    includeZombies := r.URL.Query().Get("include_zombies") == "1"
    snaps := a.store.Latest(agentID)
    if a.sql != nil {
        if dbSnaps, err := a.sql.LatestSnapshots(r.Context(), agentID); err == nil && len(dbSnaps) > 0 { snaps = dbSnaps }
    }
    nodes := make(map[int32]*ProcessNode)
    for _, s := range snaps {
        if !includeZombies && (s.Status == "Z" || s.Status == "Zombie") { continue }
        nodes[s.PID] = &ProcessNode{PID: s.PID, PPID: s.PPID, Name: s.Name, CPU: s.CPUPercent, Mem: s.MemoryPercent}
    }
    var roots []ProcessNode
    for _, n := range nodes {
        if parent, ok := nodes[n.PPID]; ok && n.PID != n.PPID { parent.Children = append(parent.Children, *n) } else { roots = append(roots, *n) }
    }
    // sort children by CPU desc then Mem desc
    var sortFn func([]ProcessNode)
    sortFn = func(list []ProcessNode){
        for i := range list { if len(list[i].Children) > 1 { sortFn(list[i].Children) } }
        sort.SliceStable(list, func(i,j int) bool {
            if list[i].CPU == list[j].CPU { return list[i].Mem > list[j].Mem }
            return list[i].CPU > list[j].CPU
        })
    }
    sortFn(roots)
    writeJSON(w, roots)
}

// Series (compressed trend)
type SeriesPoint struct { Ts time.Time `json:"ts"`; CPUAvg float64 `json:"cpu_avg"`; MemAvg float64 `json:"mem_avg"` }
func (a *API) getSeries(w http.ResponseWriter, r *http.Request) {
    agentID := r.URL.Query().Get("agent_id")
    if agentID == "" { http.Error(w, "agent_id required", 400); return }
    pidStr := chi.URLParam(r, "pid")
    pidI, _ := strconv.Atoi(pidStr)
    fromStr := r.URL.Query().Get("from")
    toStr := r.URL.Query().Get("to")
    stepStr := r.URL.Query().Get("step")
    now := time.Now()
    to := now
    if toStr != "" { if t, err := time.Parse(time.RFC3339, toStr); err==nil { to = t } }
    from := to.Add(-30 * time.Minute)
    if fromStr != "" { if f, err := time.Parse(time.RFC3339, fromStr); err==nil { from = f } }
    step := 10 * time.Second
    if stepStr != "" { if d, err := time.ParseDuration(stepStr); err==nil { step = d } }
    hist := a.store.History(agentID, int32(pidI), from)
    if a.sql != nil { if dbHist, err := a.sql.History(r.Context(), agentID, int32(pidI), from); err==nil { hist = dbHist } }
    bucketCount := int(to.Sub(from)/step) + 1
    if bucketCount <= 0 { bucketCount = 1 }
    bucketsCPU := make([]float64, bucketCount)
    bucketsMem := make([]float64, bucketCount)
    bucketsN := make([]int, bucketCount)
    for _, s := range hist {
        if s.Timestamp.Before(from) || s.Timestamp.After(to) { continue }
        idx := int(s.Timestamp.Sub(from) / step)
        if idx < 0 || idx >= bucketCount { continue }
        bucketsCPU[idx] += s.CPUPercent
        bucketsMem[idx] += float64(s.MemoryPercent)
        bucketsN[idx]++
    }
    series := make([]SeriesPoint, 0, bucketCount)
    for i:=0;i<bucketCount;i++ {
        if bucketsN[i]==0 { continue }
        ts := from.Add(time.Duration(i)*step)
        series = append(series, SeriesPoint{Ts: ts, CPUAvg: bucketsCPU[i]/float64(bucketsN[i]), MemAvg: bucketsMem[i]/float64(bucketsN[i])})
    }
    writeJSON(w, series)
}

func writeJSON(w http.ResponseWriter, v any) {
    w.Header().Set("Content-Type", "application/json")
    enc := json.NewEncoder(w)
    if err := enc.Encode(v); err != nil { log.Println("writeJSON", err) }
}
