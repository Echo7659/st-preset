import { useEffect, useState } from 'react';
import type { GatewayConfig, PresetSummary, Upstream, UpstreamInput, UpstreamModel } from '../types';
import { CopyIcon, KeyIcon, PlusIcon, RefreshIcon, ServerIcon, TrashIcon } from './Icons';

const emptyInput: UpstreamInput = {
  name: '', model_alias: '', base_url: '', api_key: '', upstream_model: '', preset_id: '', protocol: 'openai', timeout_seconds: 120, headers: {}, expose_all_models: false, models: [], enabled: true,
};

interface Props {
  items: Upstream[];
	presets: PresetSummary[];
	gateway: GatewayConfig;
  busy: boolean;
  onSave: (id: string | undefined, input: UpstreamInput) => void;
  onDelete: (id: string) => void;
	onSaveGateway: (apiKey: string) => Promise<void>;
	onDiscover: (input: { id?: string; base_url: string; api_key: string; protocol: string; timeout_seconds: number; headers: Record<string, string> }) => Promise<UpstreamModel[]>;
}

export function UpstreamSettings({ items, presets, gateway, busy, onSave, onDelete, onSaveGateway, onDiscover }: Props) {
  const [editingID, setEditingID] = useState<string>();
  const [input, setInput] = useState<UpstreamInput>(emptyInput);
  const [headersText, setHeadersText] = useState('{}');
	const [gatewayKey, setGatewayKey] = useState(gateway.api_key);
	const [models, setModels] = useState<UpstreamModel[]>([]);
	const [discovering, setDiscovering] = useState(false);
	const [discoverError, setDiscoverError] = useState('');
	useEffect(() => setGatewayKey(gateway.api_key), [gateway.api_key]);
  useEffect(() => {
    if (editingID && !items.some((item) => item.id === editingID)) startCreate();
  }, [items, editingID]);

  function startCreate() {
    setEditingID(undefined);
    setInput(emptyInput);
    setHeadersText('{}');
		setModels([]);
		setDiscoverError('');
  }

  function edit(item: Upstream) {
    setEditingID(item.id);
    setInput({
      name: item.name, model_alias: item.model_alias, base_url: item.base_url, api_key: '', upstream_model: item.upstream_model,
      preset_id: item.preset_id ?? '', protocol: item.protocol, timeout_seconds: item.timeout_seconds, headers: item.headers,
		expose_all_models: item.expose_all_models, models: item.models ?? [], enabled: item.enabled,
    });
    setHeadersText(JSON.stringify(item.headers, null, 2));
		setModels(item.models ?? []);
		setDiscoverError('');
  }

  function submit() {
    let headers: Record<string, string> = {};
    try { headers = JSON.parse(headersText) as Record<string, string>; } catch { return; }
    onSave(editingID, { ...input, headers });
  }

	async function discover() {
		let headers: Record<string, string> = {};
		try { headers = JSON.parse(headersText) as Record<string, string>; } catch { setDiscoverError('附加 Headers 不是有效 JSON'); return; }
		setDiscovering(true);
		setDiscoverError('');
		try {
			const result = await onDiscover({ id: editingID, base_url: input.base_url, api_key: input.api_key, protocol: input.protocol, timeout_seconds: input.timeout_seconds, headers });
			setModels(result);
			setInput((current) => ({ ...current, models: result }));
			if (!input.expose_all_models && !input.upstream_model && result[0]) setInput((current) => ({ ...current, upstream_model: result[0].id, model_alias: current.model_alias || result[0].id }));
		} catch (error) {
			setDiscoverError(error instanceof Error ? error.message : String(error));
		} finally {
			setDiscovering(false);
		}
	}

  return (
    <div className="upstream-page">
      <section className="page-title-row"><div><p className="eyebrow">模型路由</p><h2>上游 AI 配置</h2><p>每个渠道可以映射一个模型，也可以按上游原模型 ID 发布全部模型。</p></div><button className="secondary-button" onClick={startCreate}><PlusIcon />新建配置</button></section>
	  <section className="gateway-key-card">
		<span className="gateway-key-icon"><KeyIcon /></span>
		<div><strong>对外调用 API Key</strong><small>所有 /v1/models 和 /v1/chat/completions 请求都必须携带此 Key。</small></div>
		<input value={gatewayKey} onChange={(event) => setGatewayKey(event.target.value)} spellCheck={false} />
		<button className="icon-button" type="button" title="复制" onClick={() => navigator.clipboard.writeText(gatewayKey)}><CopyIcon /></button>
		<button className="secondary-button" type="button" disabled={busy || gatewayKey === gateway.api_key} onClick={() => onSaveGateway(gatewayKey)}>保存 Key</button>
		<button className="secondary-button" type="button" disabled={busy} onClick={() => onSaveGateway('')}>重新生成</button>
	  </section>
      <div className="upstream-layout">
        <div className="upstream-list">
          {items.map((item) => (
            <button type="button" key={item.id} className={`upstream-card ${editingID === item.id ? 'is-selected' : ''}`} onClick={() => edit(item)}>
              <span className="server-glyph"><ServerIcon /></span>
              <span><strong>{item.name}</strong><small>{item.expose_all_models ? `全部模型 · ${item.models.length} 个` : `${item.model_alias} → ${item.upstream_model}`}</small><small>预设：{presets.find((preset) => preset.id === item.preset_id)?.name ?? '当前启用预设'}</small><small>{item.base_url}</small></span>
              <i className={item.enabled ? 'status-live' : 'status-off'}>{item.enabled ? '启用' : '停用'}</i>
            </button>
          ))}
          {items.length === 0 && <div className="large-empty"><ServerIcon /><strong>还没有上游配置</strong><span>创建一个模型路由后，OpenAI 客户端即可调用中间件。</span></div>}
        </div>
        <section className="config-form">
          <header><div><h3>{editingID ? '编辑上游' : '新建上游'}</h3><p>{editingID ? 'API Key 留空时保留原值。' : '兼容 Base URL 根路径、/v1 或完整 chat/completions 地址。'}</p></div>{editingID && <button className="icon-danger" type="button" title="删除" onClick={() => onDelete(editingID)}><TrashIcon /></button>}</header>
          <div className="form-grid">
            <label><span>配置名称</span><input value={input.name} onChange={(e) => setInput({ ...input, name: e.target.value })} placeholder="例如 Gemini 主线路" /></label>
			<label><span>模型发布模式</span><select value={input.expose_all_models ? 'all' : 'single'} onChange={(event) => setInput({ ...input, expose_all_models: event.target.value === 'all' })}><option value="single">单模型映射</option><option value="all">发布渠道全部模型</option></select></label>
            <label className="form-wide"><span>Base URL</span><input value={input.base_url} onChange={(e) => setInput({ ...input, base_url: e.target.value })} placeholder="https://api.example.com/v1" /></label>
			{!input.expose_all_models && <label><span>对外模型别名</span><input value={input.model_alias} onChange={(e) => setInput({ ...input, model_alias: e.target.value })} placeholder="preset-chat" /></label>}
			<label className={`model-field ${input.expose_all_models ? 'form-wide' : ''}`}><span>{input.expose_all_models ? '渠道模型快照' : '上游模型'}</span><div>{!input.expose_all_models && <input list="upstream-model-options" value={input.upstream_model} onChange={(e) => setInput({ ...input, upstream_model: e.target.value, model_alias: input.model_alias || e.target.value })} placeholder="先获取模型或手动输入" />}<button className="secondary-button" type="button" disabled={discovering || !input.base_url} onClick={discover}><RefreshIcon />{discovering ? '获取中' : input.expose_all_models ? '刷新模型列表' : '获取模型'}</button></div><datalist id="upstream-model-options">{models.map((model) => <option value={model.id} key={model.id}>{model.name || model.owned_by || model.id}</option>)}</datalist>{discoverError && <small className="field-error">{discoverError}</small>}{models.length > 0 && <small className="field-success">已获取 {models.length} 个模型{input.expose_all_models ? '，保存时会再次验证并发布' : ''}</small>}{input.expose_all_models && models.length > 0 && <div className="model-chip-list">{models.map((model) => <span key={model.id}>{model.id}</span>)}</div>}</label>
            <label><span>API Key</span><input type="password" value={input.api_key} onChange={(e) => setInput({ ...input, api_key: e.target.value })} placeholder={editingID ? '已保存，留空不修改' : 'sk-…'} /></label>
			<label><span>绑定预设</span><select value={input.preset_id} onChange={(e) => setInput({ ...input, preset_id: e.target.value })}><option value="">未绑定（使用当前预设）</option>{presets.map((preset) => <option value={preset.id} key={preset.id}>{preset.name} · {preset.kind.toUpperCase()}</option>)}</select></label>
			<label><span>兼容类型</span><select value={input.protocol} onChange={(e) => setInput({ ...input, protocol: e.target.value })}><option value="openai">OpenAI</option><option value="gemini">Gemini OpenAI-compatible</option><option value="deepseek">DeepSeek</option><option value="kimi">Kimi</option><option value="hunyuan">混元</option><option value="compatible">其他 OpenAI-compatible</option></select></label>
            <label><span>超时（秒）</span><input type="number" value={input.timeout_seconds} onChange={(e) => setInput({ ...input, timeout_seconds: Number(e.target.value) })} /></label>
            <label className="switch-label"><span>允许对外调用</span><button type="button" className={`switch ${input.enabled ? 'is-on' : ''}`} onClick={() => setInput({ ...input, enabled: !input.enabled })}><i /></button></label>
            <label className="form-wide"><span>附加 Headers（JSON）</span><textarea className="headers-editor" value={headersText} onChange={(e) => setHeadersText(e.target.value)} spellCheck={false} /></label>
          </div>
          <button className="primary-button form-submit" type="button" disabled={busy} onClick={submit}>{busy ? '保存中…' : '保存上游配置'}</button>
        </section>
      </div>
    </div>
  );
}
