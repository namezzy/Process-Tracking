import React, { useEffect, useState } from 'react';

interface AlertEvent { rule_id: string; rule_name: string; pid: number; process_name: string; value: number; metric: string; started_at: string; last_seen: string; }

export const Alerts: React.FC = () => {
  const [alerts, setAlerts] = useState<AlertEvent[]>([]);
  useEffect(()=>{
    const t = setInterval(()=>{
      fetch('/api/v1/alerts').then(r=>r.json()).then(setAlerts).catch(()=>{});
    }, 10000);
    return ()=>clearInterval(t);
  }, []);
  return <div>
    <h3>Alerts</h3>
    <ul>
      {alerts.map(a=> <li key={a.rule_id+':'+a.pid}>{a.rule_name} pid={a.pid} {a.metric}={a.value.toFixed(1)}</li>)}
    </ul>
  </div>;
};
