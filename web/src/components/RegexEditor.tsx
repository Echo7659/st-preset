import { useEffect, useMemo, useState } from 'react';
import type { PresetDetail, RegexPreviewInput, RegexScript } from '../types';
import { CopyIcon, PlusIcon, SearchIcon, TrashIcon } from './Icons';

const placements = [
  { id: 1, label: '用户输入' },
  { id: 2, label: 'AI 输出' },
  { id: 3, label: '快捷命令' },
  { id: 5, label: '世界信息' },
  { id: 6, label: '推理' },
];

interface Props {
  preset: PresetDetail;
  busy: boolean;
  onSave: (scripts: RegexScript[]) => void;
  onPreview: (input: RegexPreviewInput) => Promise<string>;
}

function newID(): string {
  return typeof crypto.randomUUID === 'function' ? crypto.randomUUID() : `regex-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function createScript(): RegexScript {
  return {
    id: newID(),
    scriptName: '新正则脚本',
    findRegex: '/请输入查找内容/g',
    replaceString: '',
    trimStrings: [],
    placement: [2],
    disabled: true,
    markdownOnly: false,
    promptOnly: false,
    runOnEdit: true,
    substituteRegex: 0,
    minDepth: null,
    maxDepth: null,
  };
}

export function RegexEditor({ preset, busy, onSave, onPreview }: Props) {
  const [scripts, setScripts] = useState<RegexScript[]>(preset.regex_scripts ?? []);
  const [selectedID, setSelectedID] = useState<string>(preset.regex_scripts?.[0]?.id ?? '');
  const [query, setQuery] = useState('');
  const [previewInput, setPreviewInput] = useState('');
  const [previewOutput, setPreviewOutput] = useState('');
  const [previewMode, setPreviewMode] = useState<'raw' | 'prompt' | 'markdown'>('raw');
  const [previewPlacement, setPreviewPlacement] = useState(2);
  const [previewDepth, setPreviewDepth] = useState(0);
  const [previewEdit, setPreviewEdit] = useState(false);
  const [previewBusy, setPreviewBusy] = useState(false);
  const [previewError, setPreviewError] = useState('');

  useEffect(() => {
    const next = preset.regex_scripts ?? [];
    setScripts(next);
    setSelectedID(next[0]?.id ?? '');
    setPreviewOutput('');
    setPreviewError('');
  }, [preset.id, preset.revision]);

  const selectedIndex = scripts.findIndex((script) => script.id === selectedID);
  const selected = selectedIndex >= 0 ? scripts[selectedIndex] : undefined;
  const visible = useMemo(() => scripts.filter((script) => !query || `${script.scriptName} ${script.findRegex}`.toLowerCase().includes(query.toLowerCase())), [scripts, query]);
  const changed = JSON.stringify(scripts) !== JSON.stringify(preset.regex_scripts ?? []);

  function update(patch: Partial<RegexScript>) {
    setScripts((current) => current.map((script) => script.id === selectedID ? { ...script, ...patch } : script));
  }

  function addScript() {
    const script = createScript();
    setScripts((current) => [...current, script]);
    setSelectedID(script.id);
  }

  function copyScript() {
    if (!selected) return;
    const copy = { ...selected, id: newID(), scriptName: `${selected.scriptName} - 副本`, trimStrings: [...selected.trimStrings], placement: [...selected.placement] };
    setScripts((current) => [...current.slice(0, selectedIndex + 1), copy, ...current.slice(selectedIndex + 1)]);
    setSelectedID(copy.id);
  }

  function removeScript() {
    if (!selected) return;
    const next = scripts.filter((script) => script.id !== selected.id);
    setScripts(next);
    setSelectedID(next[Math.min(selectedIndex, next.length - 1)]?.id ?? '');
  }

  function move(offset: number) {
    const target = selectedIndex + offset;
    if (selectedIndex < 0 || target < 0 || target >= scripts.length) return;
    const next = [...scripts];
    const [script] = next.splice(selectedIndex, 1);
    next.splice(target, 0, script);
    setScripts(next);
  }

  async function preview() {
    setPreviewBusy(true);
    setPreviewError('');
    try {
      const output = await onPreview({
        regex_scripts: scripts,
        input: previewInput,
        placement: previewPlacement,
        is_prompt: previewMode === 'prompt',
        is_markdown: previewMode === 'markdown',
        is_edit: previewEdit,
        depth: previewDepth,
      });
      setPreviewOutput(output);
    } catch (error) {
      setPreviewError(error instanceof Error ? error.message : String(error));
    } finally {
      setPreviewBusy(false);
    }
  }

  return (
    <div className="regex-page">
      <div className="regex-toolbar">
        <div><p className="eyebrow">PRESET REGEX</p><h2>预设正则脚本</h2><p>脚本按列表顺序运行。普通输出脚本会清洗 API 正文，提示词脚本在发送给 AI 前运行。</p></div>
        <div className="regex-toolbar-actions"><span>{scripts.filter((script) => !script.disabled).length} / {scripts.length} 已启用</span><button className="secondary-button" type="button" onClick={addScript}><PlusIcon />新增脚本</button></div>
      </div>

      <div className="regex-layout">
        <aside className="regex-list-panel">
          <label className="search-box"><SearchIcon /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="搜索脚本" /></label>
          <div className="regex-list">
            {visible.map((script) => (
              <button type="button" key={script.id} className={`regex-list-item ${script.id === selectedID ? 'is-selected' : ''}`} onClick={() => setSelectedID(script.id)}>
                <i className={script.disabled ? 'is-off' : 'is-on'} />
                <span><strong>{script.scriptName}</strong><small>{script.placement.map((id) => placements.find((item) => item.id === id)?.label ?? id).join(' · ') || '未选择作用范围'}</small></span>
                <em>{script.promptOnly ? '提示词' : script.markdownOnly ? '显示' : '原始'}</em>
              </button>
            ))}
          </div>
        </aside>

        <section className="regex-editor-card">
          {!selected ? <div className="large-empty"><strong>没有正则脚本</strong><span>新增脚本或从预设重新导入。</span></div> : <>
            <header>
              <div><h3>正则表达式编辑器</h3><p>{selected.id}</p></div>
              <div className="regex-icon-actions"><button className="icon-button" type="button" title="上移" disabled={selectedIndex <= 0} onClick={() => move(-1)}>↑</button><button className="icon-button" type="button" title="下移" disabled={selectedIndex >= scripts.length - 1} onClick={() => move(1)}>↓</button><button className="icon-button" type="button" title="复制" onClick={copyScript}><CopyIcon /></button><button className="icon-danger" type="button" title="删除" onClick={removeScript}><TrashIcon /></button></div>
            </header>
            <div className="regex-form">
              <label className="form-wide"><span>脚本名称</span><input value={selected.scriptName} onChange={(event) => update({ scriptName: event.target.value })} /></label>
              <label className="form-wide"><span>查找正则表达式</span><textarea className="regex-code-input" value={selected.findRegex} onChange={(event) => update({ findRegex: event.target.value })} spellCheck={false} /></label>
              <label className="form-wide"><span>替换为</span><textarea value={selected.replaceString} onChange={(event) => update({ replaceString: event.target.value })} spellCheck={false} /></label>
              <label className="form-wide"><span>修剪掉（每行一个值）</span><textarea value={selected.trimStrings.join('\n')} onChange={(event) => update({ trimStrings: event.target.value.split('\n').filter((value) => value !== '') })} spellCheck={false} /></label>

              <fieldset className="form-wide regex-placements"><legend>作用范围</legend>{placements.map((placement) => <label key={placement.id}><input type="checkbox" checked={selected.placement.includes(placement.id)} onChange={(event) => update({ placement: event.target.checked ? [...selected.placement, placement.id] : selected.placement.filter((id) => id !== placement.id) })} /><span>{placement.label}</span></label>)}</fieldset>

              <label><span>最小深度</span><input type="number" placeholder="无限" value={selected.minDepth ?? ''} onChange={(event) => update({ minDepth: event.target.value === '' ? null : Number(event.target.value) })} /></label>
              <label><span>最大深度</span><input type="number" placeholder="无限" value={selected.maxDepth ?? ''} onChange={(event) => update({ maxDepth: event.target.value === '' ? null : Number(event.target.value) })} /></label>
              <label><span>查找时的宏</span><select value={selected.substituteRegex} onChange={(event) => update({ substituteRegex: Number(event.target.value) })}><option value={0}>不替换</option><option value={1}>原样替换</option><option value={2}>转义后替换</option></select></label>
              <div className="regex-switches">
                <button type="button" className={`check-option ${!selected.disabled ? 'is-on' : ''}`} onClick={() => update({ disabled: !selected.disabled })}><i />已启用</button>
                <button type="button" className={`check-option ${selected.runOnEdit ? 'is-on' : ''}`} onClick={() => update({ runOnEdit: !selected.runOnEdit })}><i />在编辑时运行</button>
                <button type="button" className={`check-option ${selected.markdownOnly ? 'is-on' : ''}`} onClick={() => update({ markdownOnly: !selected.markdownOnly })}><i />仅格式显示</button>
                <button type="button" className={`check-option ${selected.promptOnly ? 'is-on' : ''}`} onClick={() => update({ promptOnly: !selected.promptOnly })}><i />仅格式提示词</button>
              </div>
            </div>
          </>}
        </section>
      </div>

      <section className="regex-preview-card">
        <header><div><h3>测试模式</h3><p>使用当前未保存的完整脚本列表执行，便于核对顺序、深度和作用范围。</p></div><button className="secondary-button" type="button" disabled={previewBusy} onClick={preview}>{previewBusy ? '处理中…' : '运行正则'}</button></header>
        <div className="regex-preview-controls">
          <label><span>处理阶段</span><select value={previewMode} onChange={(event) => setPreviewMode(event.target.value as typeof previewMode)}><option value="raw">原始消息</option><option value="prompt">发送给 AI</option><option value="markdown">格式显示</option></select></label>
          <label><span>作用范围</span><select value={previewPlacement} onChange={(event) => setPreviewPlacement(Number(event.target.value))}>{placements.map((placement) => <option key={placement.id} value={placement.id}>{placement.label}</option>)}</select></label>
          <label><span>消息深度</span><input type="number" value={previewDepth} onChange={(event) => setPreviewDepth(Number(event.target.value))} /></label>
          <label className="preview-edit-check"><input type="checkbox" checked={previewEdit} onChange={(event) => setPreviewEdit(event.target.checked)} /><span>模拟编辑消息</span></label>
        </div>
        <div className="regex-preview-grid"><label><span>测试文本</span><textarea value={previewInput} onChange={(event) => setPreviewInput(event.target.value)} /></label><label><span>处理结果</span><textarea value={previewOutput} readOnly /></label></div>
        {previewError && <p className="field-error">{previewError}</p>}
        {previewMode === 'markdown' && previewOutput && <div className="regex-visual-preview"><span>格式显示预览</span><iframe title="正则格式显示预览" sandbox="" srcDoc={`<!doctype html><meta charset="utf-8"><style>body{background:#121513;color:#e6e9e7;font:15px/1.7 system-ui;padding:20px}details{margin:8px 0}</style>${previewOutput}`} /></div>}
      </section>

      <div className="sticky-save">
        <span>{changed ? '正则脚本已修改' : `脚本与 revision ${preset.revision} 一致`}</span>
        <button className="primary-button" type="button" disabled={!changed || busy} onClick={() => onSave(scripts)}>{busy ? '保存中…' : '保存新 revision'}</button>
      </div>
    </div>
  );
}
