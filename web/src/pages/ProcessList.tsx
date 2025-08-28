import React, { useEffect, useState } from 'react';

interface ProcessSnapshot {
  pid: number;
  name: string;
  cpu_percent: number;
  memory_percent: number;
  status: string;
  username: string;
}

export const ProcessList: React.FC<{agentId: string}> = ({agentId}) => {
  const [data, setData] = useState<ProcessSnapshot[]>([]);
  const [filter, setFilter] = useState('');
  useEffect(()=>{
    const t = setInterval(()=>{
      fetch(`/api/v1/processes?agent_id=${agentId}`)
        .then(r=>r.json())
        .then(setData)
        .catch(()=>{});
    }, 5000);
    return ()=>clearInterval(t);
  }, [agentId]);
  const filtered = data.filter(p=>!filter || p.name.includes(filter));
  return (
    <div>
      <h3>Processes</h3>
      <input placeholder='filter name' value={filter} onChange={e=>setFilter(e.target.value)} />
      <table border={1} cellPadding={4} style={{marginTop:8, fontSize:12}}>
        <thead>
          <tr><th>PID</th><th>Name</th><th>CPU%</th><th>Mem%</th><th>Status</th><th>User</th></tr>
        </thead>
        <tbody>
          {filtered.sort((a,b)=>b.cpu_percent-a.cpu_percent).slice(0,100).map(p=>
            <tr key={p.pid}>
              <td>{p.pid}</td>
              <td>{p.name}</td>
              <td>{p.cpu_percent.toFixed(1)}</td>
              <td>{p.memory_percent.toFixed(1)}</td>
              <td>{p.status}</td>
              <td>{p.username}</td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
};
