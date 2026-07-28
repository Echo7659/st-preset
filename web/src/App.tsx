import { useCallback, useEffect, useState } from 'react';
import { api, ConsoleAuthRequiredError, consoleAuthExpiredEvent } from './api';
import { DebugView } from './components/DebugView';
import { DownloadIcon, LogoutIcon, PulseIcon, ServerIcon, SlidersIcon, TrashIcon } from './components/Icons';
import { LoginPage, SessionLoading } from './components/LoginPage';
import { PresetPanel } from './components/PresetPanel';
import { PresetSidebar } from './components/PresetSidebar';
import { PromptEditor } from './components/PromptEditor';
import { RegexEditor } from './components/RegexEditor';
import { UpstreamSettings } from './components/UpstreamSettings';
import type { ConsoleSession, DebugRecord, GatewayConfig, PresetDetail, PresetDocument, PresetSettings, PresetSummary, Upstream, UpstreamInput } from './types';

type Page = 'presets' | 'upstreams' | 'debug';
type PresetTab = 'panel' | 'prompts' | 'regex' | 'json';
type AuthState = 'checking' | 'authenticated' | 'unauthenticated';

export default function App() {
	const [authState, setAuthState] = useState<AuthState>('checking');
	const [session, setSession] = useState<ConsoleSession>();
  const [page, setPage] = useState<Page>('presets');
  const [tab, setTab] = useState<PresetTab>('panel');
  const [presets, setPresets] = useState<PresetSummary[]>([]);
  const [preset, setPreset] = useState<PresetDetail>();
  const [upstreams, setUpstreams] = useState<Upstream[]>([]);
	const [gateway, setGateway] = useState<GatewayConfig>({ api_key: '' });
  const [debugItems, setDebugItems] = useState<DebugRecord[]>([]);
  const [debugItem, setDebugItem] = useState<DebugRecord>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ type: 'ok' | 'error'; text: string }>();

  const report = useCallback((error: unknown, success?: string) => {
		if (error instanceof ConsoleAuthRequiredError) return;
    setNotice(error ? { type: 'error', text: error instanceof Error ? error.message : String(error) } : { type: 'ok', text: success ?? '操作完成' });
    window.setTimeout(() => setNotice(undefined), 3800);
  }, []);

  const refreshPresets = useCallback(async (preferredID?: string) => {
    const items = await api.listPresets();
    setPresets(items);
    const id = preferredID ?? preset?.id ?? items.find((item) => item.active)?.id ?? items[0]?.id;
    if (id && items.some((item) => item.id === id)) setPreset(await api.getPreset(id));
    else setPreset(undefined);
  }, [preset?.id]);

	const clearConsoleState = useCallback(() => {
		setSession(undefined);
		setAuthState('unauthenticated');
		setPresets([]);
		setPreset(undefined);
		setUpstreams([]);
		setDebugItems([]);
		setDebugItem(undefined);
		setNotice(undefined);
	}, []);

	useEffect(() => {
		let active = true;
		api.getConsoleSession()
			.then((current) => {
				if (!active) return;
				setSession(current);
				setAuthState('authenticated');
			})
			.catch(() => {
				if (active) setAuthState('unauthenticated');
			});
		return () => { active = false; };
	}, []);

	useEffect(() => {
		const expire = () => clearConsoleState();
		window.addEventListener(consoleAuthExpiredEvent, expire);
		return () => window.removeEventListener(consoleAuthExpiredEvent, expire);
	}, [clearConsoleState]);

	useEffect(() => {
		if (authState === 'authenticated') refreshPresets().catch(report);
	}, [authState]);

  useEffect(() => {
		if (authState !== 'authenticated') return;
		if (page === 'upstreams') Promise.all([api.listUpstreams(), api.getGatewayConfig()]).then(([items, configuration]) => { setUpstreams(items); setGateway(configuration); }).catch(report);
    if (page === 'debug') api.listDebug().then(setDebugItems).catch(report);
  }, [authState, page, report]);

  async function run(action: () => Promise<void>, success: string) {
    setBusy(true);
    try { await action(); report(null, success); } catch (error) { report(error); } finally { setBusy(false); }
  }

	async function login(username: string, password: string) {
		const current = await api.loginConsole(username, password);
		setSession(current);
		setAuthState('authenticated');
	}

	async function logout() {
		try {
			await api.logoutConsole();
		} finally {
			clearConsoleState();
		}
	}

	if (authState === 'checking') return <SessionLoading />;
	if (authState === 'unauthenticated') return <LoginPage onLogin={login} />;

  return (
    <div className="app-shell">
      <nav className="rail">
        <div className="brand-mark"><span>鲸</span></div>
        <button className={page === 'presets' ? 'is-active' : ''} onClick={() => setPage('presets')} title="预设"><SlidersIcon /></button>
        <button className={page === 'upstreams' ? 'is-active' : ''} onClick={() => setPage('upstreams')} title="上游"><ServerIcon /></button>
        <button className={page === 'debug' ? 'is-active' : ''} onClick={() => setPage('debug')} title="Debug"><PulseIcon /></button>
				<div className="rail-spacer" />
				<button className="logout-button" onClick={logout} title={`退出账号 ${session?.username ?? 'wscz'}`}><LogoutIcon /></button>
				<span className="version-mark">v0.1</span>
      </nav>

      {page === 'presets' && <PresetSidebar presets={presets} selectedID={preset?.id} busy={busy} onSelect={(id) => api.getPreset(id).then(setPreset).catch(report)} onImport={(file) => run(async () => { const imported = await api.importPreset(file); await refreshPresets(imported.id); setTab('panel'); }, '预设已导入并完成适配')} />}

      <main className={`workspace page-${page}`}>
        {page === 'presets' && (!preset ? <div className="welcome-empty"><div className="brand-mark large"><span>鲸</span></div><h1>预设中间件</h1><p>导入 TG.json 或 v4.json 后开始配置。</p></div> : <>
          <header className="preset-header">
            <div><p className="breadcrumb">预设库 / <span>{preset.name}</span></p><div className="title-line"><h1>{preset.name}</h1><span className={`kind-badge kind-${preset.kind}`}>{preset.kind.toUpperCase()}</span>{preset.active && <span className="current-badge">当前启用</span>}</div><p>revision {preset.revision} · 更新于 {new Date(preset.updated_at).toLocaleString()}</p></div>
            <div className="header-actions">
              {!preset.active && <button className="secondary-button" disabled={busy} onClick={() => run(async () => { await api.activatePreset(preset.id); await refreshPresets(preset.id); }, '已切换当前预设')}>设为当前预设</button>}
              <button className="icon-button" disabled={busy} onClick={() => run(() => api.exportPreset(preset.id, preset.name), '预设已导出')} title="导出当前版本"><DownloadIcon /></button>
              {!preset.active && <button className="icon-danger" title="删除预设" onClick={() => run(async () => { await api.deletePreset(preset.id); setPreset(undefined); await refreshPresets(); }, '预设已删除')}><TrashIcon /></button>}
            </div>
          </header>
          <div className="tabs"><button className={tab === 'panel' ? 'is-active' : ''} onClick={() => setTab('panel')}>预设设置</button><button className={tab === 'prompts' ? 'is-active' : ''} onClick={() => setTab('prompts')}>条目编辑 <span>{preset.document.prompts.length}</span></button><button className={tab === 'regex' ? 'is-active' : ''} onClick={() => setTab('regex')}>正则脚本 <span>{preset.regex_scripts.length}</span></button><button className={tab === 'json' ? 'is-active' : ''} onClick={() => setTab('json')}>JSON 预览</button></div>
          <div className="content-scroll">
            {tab === 'panel' && <PresetPanel preset={preset} busy={busy} onSave={(settings: PresetSettings) => run(async () => setPreset(await api.updateSettings(preset.id, settings)), '设置已保存并开始生效')} />}
            {tab === 'prompts' && <PromptEditor preset={preset} busy={busy} onSave={(document: PresetDocument) => run(async () => setPreset(await api.updateDocument(preset.id, document)), '提示词文档已保存')} />}
			{tab === 'regex' && <RegexEditor preset={preset} busy={busy} onSave={(scripts) => run(async () => setPreset(await api.updateRegexScripts(preset.id, scripts)), '预设正则脚本已保存并开始生效')} onPreview={(input) => api.previewRegex(preset.id, input)} />}
            {tab === 'json' && <div className="json-preview"><div><h2>规范化预设</h2><p>这里展示中间件实际使用的当前 revision。原始导入文件可通过导出地址的 original=true 参数获取。</p></div><pre>{JSON.stringify(preset.document, null, 2)}</pre></div>}
          </div>
        </>)}

        {page === 'upstreams' && <UpstreamSettings items={upstreams} presets={presets} gateway={gateway} busy={busy} onSave={(id: string | undefined, input: UpstreamInput) => run(async () => { await api.saveUpstream(id, input); setUpstreams(await api.listUpstreams()); }, '上游配置已保存')} onDelete={(id) => run(async () => { await api.deleteUpstream(id); setUpstreams(await api.listUpstreams()); }, '上游配置已删除')} onSaveGateway={(apiKey) => run(async () => setGateway(await api.updateGatewayConfig(apiKey)), apiKey ? '对外 API Key 已更新' : '已生成新的对外 API Key')} onDiscover={api.discoverModels} />}
        {page === 'debug' && <DebugView items={debugItems} selected={debugItem} onSelect={(id) => api.getDebug(id).then(setDebugItem).catch(report)} onRefresh={() => api.listDebug().then(setDebugItems).catch(report)} />}
      </main>
      {notice && <div className={`toast toast-${notice.type}`}>{notice.text}</div>}
    </div>
  );
}
