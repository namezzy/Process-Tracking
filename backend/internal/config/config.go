package config

import (
    "os"
    "time"
    "gopkg.in/yaml.v3"
)

type AgentConfig struct {
    AgentID   string        `yaml:"agent_id"`
    ServerURL string        `yaml:"server_url"`
    Interval  time.Duration `yaml:"interval"`
}

type ServerConfig struct {
    BindAddr      string        `yaml:"bind_addr"`
    Retention     time.Duration `yaml:"retention"`
    EvalInterval  time.Duration `yaml:"eval_interval"`
    MaxSnapshots  int           `yaml:"max_snapshots"`
    DBDsn         string        `yaml:"db_dsn"`
    Persistence   bool          `yaml:"persistence"`
}

func LoadAgentConfig(path string) (AgentConfig, error) {
    c := AgentConfig{Interval: 5 * time.Second, ServerURL: "http://localhost:8080", AgentID: hostnameFallback()}
    b, err := os.ReadFile(path)
    if err != nil {
        return c, err
    }
    if err := yaml.Unmarshal(b, &c); err != nil {
        return c, err
    }
    if c.AgentID == "" { c.AgentID = hostnameFallback() }
    if c.Interval <= 0 { c.Interval = 5 * time.Second }
    return c, nil
}

func LoadServerConfig(path string) (ServerConfig, error) {
    c := ServerConfig{BindAddr: ":8080", Retention: time.Hour, EvalInterval: 10 * time.Second, MaxSnapshots: 3600, Persistence: false}
    b, err := os.ReadFile(path)
    if err != nil {
        return c, err
    }
    if err := yaml.Unmarshal(b, &c); err != nil {
        return c, err
    }
    if c.EvalInterval <= 0 { c.EvalInterval = 10 * time.Second }
    if c.Retention <= 0 { c.Retention = time.Hour }
    if c.MaxSnapshots <= 0 { c.MaxSnapshots = 3600 }
    return c, nil
}

func hostnameFallback() string {
    h, _ := os.Hostname()
    if h == "" { return "agent-unknown" }
    return h
}
