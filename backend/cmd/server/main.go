package main

import (
    "context"
    "flag"
    "log"
    "net/http"
    "time"
    "process-tracking/backend/internal/config"
    svr "process-tracking/backend/internal/server"
    "process-tracking/backend/internal/server/sqlstore"
    "process-tracking/backend/internal/model"
)

func main() {
    cfgPath := flag.String("config", "server.yaml", "server config path")
    flag.Parse()
    cfg, err := config.LoadServerConfig(*cfgPath)
    if err != nil { log.Println("using default server config (could not load)", err) }
    store := svr.NewInMemoryStorage(cfg.MaxSnapshots)
    alerts := svr.NewAlertEngine(store)
    // Example rule: cpu > 80 for 1m for process named "someproc"
    alerts.AddRule(model.AlertRule{ID: "rule1", Name: "High CPU", ProcessName: "", Metric: "cpu_percent", Operator: ">", Threshold: 80, Duration: time.Minute, Enabled: true})
    api := svr.NewAPI(store, alerts)
    if cfg.Persistence && cfg.DBDsn != "" {
        ctx := context.Background()
        db, err := sqlstore.Open(ctx, cfg.DBDsn)
        if err != nil { log.Println("sql open failed", err) } else {
            api = api.WithSQL(db)
            alerts = alerts.WithPersister(db)
            // reload rules AFTER persister attach
            if rules, err := db.ListAlertRules(ctx); err == nil { for _, r := range rules { alerts.AddRule(r) } }
        }
    }

    go func(){
        ticker := time.NewTicker(cfg.EvalInterval)
        for now := range ticker.C {
            alerts.Evaluate(now)
        }
    }()

    log.Println("server listening on", cfg.BindAddr)
    if err := http.ListenAndServe(cfg.BindAddr, api.Router()); err != nil {
        log.Fatal(err)
    }
}
