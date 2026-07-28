import { useEffect, useMemo, useState } from 'react';
import type { PresetDetail, PresetDocument } from '../types';
import { CheckIcon, SearchIcon } from './Icons';

interface Props {
  preset: PresetDetail;
  busy: boolean;
  onSave: (document: PresetDocument) => void;
}

export function PromptEditor({ preset, busy, onSave }: Props) {
  const [document, setDocument] = useState<PresetDocument>(preset.document);
  const [query, setQuery] = useState('');
  const [expanded, setExpanded] = useState<string>();
  useEffect(() => {
    setDocument(preset.document);
    setExpanded(undefined);
  }, [preset]);

  const enabledMap = useMemo(() => {
    const result: Record<string, boolean> = {};
    document.prompt_order.forEach((group) => group.order.forEach((item) => { result[item.identifier] = item.enabled; }));
    return result;
  }, [document.prompt_order]);
  const visible = useMemo(() => document.prompts.filter((prompt) =>
    !query || `${prompt.name} ${prompt.identifier} ${prompt.content}`.toLowerCase().includes(query.toLowerCase())), [document.prompts, query]);
  const changed = JSON.stringify(document) !== JSON.stringify(preset.document);

  function setEnabled(identifier: string, enabled: boolean) {
    setDocument((current) => ({
      ...current,
      prompt_order: current.prompt_order.map((group) => ({
        ...group,
        order: group.order.map((item) => item.identifier === identifier ? { ...item, enabled } : item),
      })),
    }));
  }

  function updateContent(identifier: string, content: string) {
    setDocument((current) => ({
      ...current,
      prompts: current.prompts.map((prompt) => prompt.identifier === identifier ? { ...prompt, content } : prompt),
    }));
  }

  return (
    <div className="editor-page">
      <div className="editor-toolbar">
        <label className="search-box"><SearchIcon /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="搜索名称、identifier 或内容" /></label>
        <span>{visible.length} / {document.prompts.length} 个条目</span>
      </div>
      <div className="prompt-table">
        <div className="prompt-table-head"><span>状态</span><span>条目</span><span>角色</span><span>内容摘要</span></div>
        {visible.map((prompt) => {
          const open = expanded === prompt.identifier;
          return (
            <div className={`prompt-entry ${open ? 'is-open' : ''}`} key={prompt.identifier}>
              <div className="prompt-row" onClick={() => setExpanded(open ? undefined : prompt.identifier)}>
                <button
                  type="button"
                  className={`mini-toggle ${enabledMap[prompt.identifier] ? 'is-on' : ''}`}
                  onClick={(event) => { event.stopPropagation(); setEnabled(prompt.identifier, !enabledMap[prompt.identifier]); }}
                  aria-label={enabledMap[prompt.identifier] ? '关闭条目' : '启用条目'}
                >{enabledMap[prompt.identifier] && <CheckIcon />}</button>
                <span><strong>{prompt.name || '未命名条目'}</strong><small>{prompt.identifier}</small></span>
                <span className="role-pill">{prompt.role || 'system'}</span>
                <span className="content-preview">{prompt.marker ? '动态 marker' : (prompt.content || '空内容')}</span>
              </div>
              {open && (
                <div className="prompt-edit-area">
                  <label>提示词内容<textarea value={prompt.content} onChange={(event) => updateContent(prompt.identifier, event.target.value)} disabled={prompt.marker} /></label>
                  {prompt.marker && <p>该条目是动态 marker，内容由请求的 preset_context 注入。</p>}
                </div>
              )}
            </div>
          );
        })}
      </div>
      <div className="sticky-save">
        <span>{changed ? '提示词条目已修改' : `文档与 revision ${preset.revision} 一致`}</span>
        <button className="primary-button" disabled={!changed || busy} type="button" onClick={() => onSave(document)}>{busy ? '保存中…' : '保存新 revision'}</button>
      </div>
    </div>
  );
}
