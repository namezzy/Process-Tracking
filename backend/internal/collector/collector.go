package collector

import (
    "context"
    "time"
    "github.com/shirou/gopsutil/v3/process"
    "github.com/shirou/gopsutil/v3/cpu"
    "github.com/shirou/gopsutil/v3/mem"
    "process-tracking/backend/internal/model"
)

// CollectProcesses gathers a snapshot of all processes.
func CollectProcesses(ctx context.Context, agentID string) ([]model.ProcessSnapshot, error) {
    pids, err := process.Pids()
    if err != nil { return nil, err }
    var snapshots []model.ProcessSnapshot
    now := time.Now().UTC()
    for _, pid := range pids {
        select { case <-ctx.Done(): return snapshots, ctx.Err(); default: }
        p, err := process.NewProcess(pid)
        if err != nil { continue }
        name, _ := p.Name()
        cmd, _ := p.Cmdline()
        user, _ := p.Username()
        status, _ := p.Status()
        cpuPercent, _ := p.CPUPercent()
        memInfo, _ := p.MemoryInfo()
        memPercent, _ := p.MemoryPercent()
        ppid, _ := p.Ppid()
        numThreads, _ := p.NumThreads()
        var openFDs int32
        if fds, err := p.NumFDs(); err == nil { openFDs = fds }
        var netConns int
        var ports []int
        if conns, err := p.ConnectionsWithContext(ctx, "inet"); err == nil {
            netConns = len(conns)
            // collect listening ports
            for _, c := range conns { if c.Status == "LISTEN" && c.Laddr.Port != 0 { ports = append(ports, int(c.Laddr.Port)) } }
        }
        var readBytes, writeBytes uint64
        if ioStat, err := p.IOCounters(); err == nil && ioStat != nil {
            readBytes = ioStat.ReadBytes
            writeBytes = ioStat.WriteBytes
        }
        snapshots = append(snapshots, model.ProcessSnapshot{
            AgentID: agentID,
            Timestamp: now,
            PID: pid,
            PPID: ppid,
            Name: name,
            Cmdline: cmd,
            Username: user,
            Status: status,
            CPUPercent: cpuPercent,
            MemoryRSS: func() uint64 { if memInfo!=nil { return memInfo.RSS }; return 0 }(),
            MemoryPercent: memPercent,
            NumThreads: numThreads,
            OpenFDs: openFDs,
            NetConns: netConns,
            ReadBytes: readBytes,
            WriteBytes: writeBytes,
            Ports: ports,
        })
    }
    // Optionally gather system CPU/mem once to warm up percentages
    cpu.Percent(0, false)
    mem.VirtualMemory()
    return snapshots, nil
}
