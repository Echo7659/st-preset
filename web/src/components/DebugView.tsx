import type { DebugRecord } from '../types';
import { PulseIcon, RefreshIcon } from './Icons';

interface Props {
  items: DebugRecord[];
  selected?: DebugRecord;
  onSelect: (id: string) => void;
  onRefresh: () => void;
}

export function DebugView({ items, selected, onSelect, onRefresh }: Props) {
  return (
    <div className="debug-page">
      <section className="page-title-row"><div><p className="eyebrow">请求轨迹</p><h2>Debug 记录</h2><p>查看原始请求、提示词编译阶段和最终上游状态。</p></div><button className="secondary-button" onClick={onRefresh}><RefreshIcon />刷新</button></section>
      <div className="debug-layout">
        <div className="debug-list">
          {items.map((item) => <button type="button" key={item.id} className={selected?.id === item.id ? 'is-selected' : ''} onClick={() => onSelect(item.id)}><span className={item.error ? 'request-bad' : 'request-good'}><PulseIcon /></span><span><strong>{item.model}</strong><small>{new Date(item.created_at).toLocaleString()}</small></span><span className="request-meta"><b>{item.upstream_status || 'ERR'}</b><small>{item.duration_ms} ms</small></span></button>)}
          {items.length === 0 && <div className="large-empty"><PulseIcon /><strong>尚无请求记录</strong><span>调用 /v1/chat/completions 后会在这里显示处理轨迹。</span></div>}
        </div>
        <section className="debug-detail">
          {!selected ? <div className="large-empty"><PulseIcon /><strong>选择一条请求</strong><span>详细内容只在本机管理页面展示。</span></div> : <>
            <header><div><h3>{selected.model}</h3><p>{selected.id}</p></div><span className={selected.error ? 'error-badge' : 'success-badge'}>{selected.error ? '失败' : `HTTP ${selected.upstream_status}`}</span></header>
            {selected.error && <div className="error-callout">{selected.error}</div>}
            <h4>原始请求</h4><pre>{JSON.stringify(selected.request, null, 2)}</pre>
            {selected.stages?.map((stage, index) => <div className="debug-stage" key={`${stage.name}-${index}`}><h4><span>{index + 1}</span>{stage.name}</h4>{stage.note && <p>{stage.note}</p>}<pre>{JSON.stringify(stage.after ?? stage.before, null, 2)}</pre></div>)}
          </>}
        </section>
      </div>
    </div>
  );
}
