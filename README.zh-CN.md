<div align="center">
<h1>分布式进程监控系统</h1>
<p><strong>轻量、可扩展、容器友好的主机进程与资源可观测平台。</strong></p>
<p>
<a href="#概述">概述</a> ·
<a href="#特性">特性</a> ·
<a href="#快速开始">快速开始</a> ·
<a href="#api">API</a> ·
<a href="README.md">English</a>
</p>
<p>
<img alt="Go Version" src="https://img.shields.io/badge/go-1.22%2B-00ADD8?logo=go&logoColor=white" />
<img alt="React" src="https://img.shields.io/badge/React-18-61DAFB?logo=react&logoColor=white" />
<img alt="License" src="https://img.shields.io/badge/License-MIT-green.svg" />
<img alt="Docker" src="https://img.shields.io/badge/docker-ready-2496ED?logo=docker&logoColor=white" />
<img alt="Status" src="https://img.shields.io/badge/status-alpha-orange" />
<a href="https://github.com/namezzy/Process-Tracking/actions"><img alt="CI" src="https://github.com/namezzy/Process-Tracking/actions/workflows/ci.yml/badge.svg" /></a>
<a href="https://codecov.io/gh/namezzy/Process-Tracking"><img alt="Coverage" src="https://codecov.io/gh/namezzy/Process-Tracking/branch/main/graph/badge.svg" /></a>
</p>
</div>

## 预览
| 进程列表 | 告警/进程树 (占位) |
|----------|-------------------|
| ![Process List](docs/screenshot_process_list.png) | ![Alerts](docs/screenshot_alerts.png) |

> 以上为占位截图，可替换 `docs/` 下图片。

## 概述
组件：
- Go Agent：定期使用 gopsutil 采样本机进程信息与指标。
- Go Server：接收批量数据，缓存在内存/写入 PostgreSQL，可执行告警规则，提供 REST 与 Prometheus。
- React Web：进程列表 + 告警展示（图表与更多交互可继续扩展）。
- Docker Compose：一键启动测试环境。

适用场景：基础运维教学、轻量巡检、快速自定义 SRE 工具原型、对进程异常（高 CPU/内存）快速告警。

## 特性
| 模块 | 状态 | 说明 |
|------|------|------|
| 进程快照(pid/name/cmdline/user/status/tree) | ✔ | `/processes` & `/processes/tree` |
| 资源指标 (CPU%、RSS、内存%、线程) | ✔ | gopsutil |
| 扩展指标 (FD、网络连接、端口、IO字节) | ✔ | open_fds / net_conns / ports / read_bytes / write_bytes |
| 采样间隔可配置 | ✔ | agent.yaml |
| 高级过滤 | ✔ | name/pid/status/cpu_gt/mem_gt/port |
| 趋势序列 API | ✔ | `/processes/{pid}/series` 桶平均 |
| 阈值+持续时长告警 | ✔ | 内存 + 持久化事件 |
| 告警规则 CRUD | ✔ | 启用持久化后 |
| 告警事件持久化 | ✔ | alert_events upsert |
| Prometheus 指标 | ✔ | `/metrics` |
| PostgreSQL 持久化 | ✔ | `persistence: true` |
| 启动/退出事件 | 🚧 | 计划中 |
| 权限 / 多租户 | 🚧 | 计划中 |

## 快速开始
```bash
docker compose up --build
```
访问：
- API: http://localhost:8080
- UI:  http://localhost:3000

示例：
```bash
curl 'http://localhost:8080/api/v1/processes?agent_id=agent1'
```

本地运行（非容器）：
```bash
cd backend
go run ./cmd/server -config ../server.yaml
```
另开终端：
```bash
cd backend
go run ./cmd/agent -config ../agent.yaml
```

前端开发：
```bash
cd web
npm install
npm run dev
```

## 配置
`agent.yaml`
```yaml
agent_id: agent1
server_url: http://server:8080
interval: 5s
```
`server.yaml`
```yaml
bind_addr: :8080
retention: 1h
eval_interval: 15s
max_snapshots: 7200
persistence: false
db_dsn: postgres://user:pass@postgres:5432/procmon?sslmode=disable
```

## API <a id="api"></a>
| 方法 | 路径 | 说明 |
|------|------|------|
| POST | /api/v1/agents/{agentID}/processes | Agent 上传批量快照 |
| GET | /api/v1/processes?... | 当前快照（支持过滤） |
| GET | /api/v1/processes/{pid}/history?... | 原始历史点 |
| GET | /api/v1/processes/{pid}/series?... | 压缩趋势桶平均 |
| GET | /api/v1/processes/tree?agent_id=... | 进程树 (CPU/内存排序) |
| GET | /api/v1/alerts | 活动告警 |
| GET | /api/v1/alert-rules | 规则列表（持久化） |
| POST/PUT/DELETE | /api/v1/alert-rules | 规则管理 |
| GET | /metrics | Prometheus 指标 |

### 使用示例
上传进程样本：
```bash
curl -X POST http://localhost:8080/api/v1/agents/agent1/processes \
  -H 'Content-Type: application/json' \
  -d '{"agent_id":"agent1","interval_s":5,"samples":[{"pid":1234,"ppid":1,"name":"demo","cmdline":"/usr/bin/demo","username":"root","status":"R","cpu_percent":12.5,"memory_rss":2048000,"memory_percent":0.4,"num_threads":5}]}'
```
高 CPU 过滤：
```bash
curl 'http://localhost:8080/api/v1/processes?agent_id=agent1&cpu_gt=50'
```
创建告警规则：
```bash
curl -X POST http://localhost:8080/api/v1/alert-rules \
  -H 'Content-Type: application/json' \
  -d '{"id":"rule_high_cpu","name":"High CPU","metric":"cpu_percent","operator":">","threshold":80,"duration":"60s","enabled":true}'
```
趋势序列：
```bash
curl 'http://localhost:8080/api/v1/processes/1234/series?agent_id=agent1&step=15s&from=$(date -u -d "5 min ago" +%Y-%m-%dT%H:%M:%SZ)'
```

告警规则 JSON：
```json
{
  "id": "rule_high_cpu",
  "name": "High CPU",
  "metric": "cpu_percent",
  "operator": ">",
  "threshold": 80,
  "duration": "60s",
  "enabled": true
}
```

## 扩展指南
| 目标 | 位置 | 方法 |
|------|------|------|
| 新增指标 | collector.go | 采集后添加到 ProcessSnapshot |
| 更多持久化字段 | sqlstore.go | ALTER TABLE + CopyFrom |
| 新告警指标 | alerts.go | 扩展 metricValue |
| 权限 | api.go | 中间件校验 JWT/OAuth |
| 进程事件 | ingest | 保存上一批 PID 集合 diff |

## 运行注意
- `max_snapshots` 控制内存占用；高频采样请调小或启用数据库。
- CPU 百分比精度受采样间隔影响，可考虑双次采样差值方案。
- 避免直接把所有 PID 暴露为 Prometheus 指标（基数过高）。

## 路线图
1. 告警事件查询接口。
2. 进程启动/退出事件 & Webhook。
3. 图表与规则管理前端增强。
4. 高级规则（增长率、缺失进程、僵尸检测）。
5. 多租户 + 权限。

## 许可
MIT（发布前添加 LICENSE）。

---
English version: see `README.md`.
