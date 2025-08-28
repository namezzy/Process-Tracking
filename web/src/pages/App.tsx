import React, { useEffect, useState } from 'react';
import { ProcessList } from './ProcessList';
import { Alerts } from './Alerts';

export const App: React.FC = () => {
  const [agentId, setAgentId] = useState('agent1');
  return (
    <div style={{fontFamily:'sans-serif', padding:16}}>
      <h2>Process Tracking</h2>
      <div>
        Agent: <input value={agentId} onChange={e=>setAgentId(e.target.value)} />
      </div>
      <div style={{display:'flex', gap:32}}>
        <ProcessList agentId={agentId} />
        <Alerts />
      </div>
    </div>
  );
};
