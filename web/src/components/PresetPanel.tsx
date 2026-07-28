import { useEffect, useMemo, useState } from 'react';
import type { PanelGroup, PresetDetail, PresetSettings } from '../types';
import { CheckIcon } from './Icons';

interface Props {
  preset: PresetDetail;
  busy: boolean;
  onSave: (settings: PresetSettings) => void;
}

export function PresetPanel({ preset, busy, onSave }: Props) {
  const [settings, setSettings] = useState<PresetSettings>(preset.settings);
  useEffect(() => setSettings(preset.settings), [preset]);
  const changed = useMemo(() => JSON.stringify(settings) !== JSON.stringify(preset.settings), [settings, preset.settings]);

  function choose(group: PanelGroup, optionID: string) {
    setSettings((current) => {
      const selected = current.selections[group.id] ?? [];
      const next = group.mode === 'single'
        ? (selected.includes(optionID) ? [] : [optionID])
        : (selected.includes(optionID) ? selected.filter((id) => id !== optionID) : [...selected, optionID]);
      return { ...current, selections: { ...current.selections, [group.id]: next } };
    });
  }

  return (
    <div className="panel-page">
      <section className="panel-intro">
        <div>
          <p className="eyebrow">预设自带配置</p>
          <h2>{preset.panel.title}</h2>
          {preset.panel.description && <p>{preset.panel.description}</p>}
        </div>
        <div className="stats-row">
          {preset.panel.stats?.map((stat) => <span key={stat.label}><strong>{stat.value}</strong>{stat.label}</span>)}
        </div>
      </section>

      {preset.kind === 'v4' && (
        <section className="runtime-strip">
          <span><small>消息压缩</small><strong>相邻合并 + 单 user 历史</strong></span>
          <span><small>停止标记</small><strong>{preset.runtime.stop_strings?.length ?? 0} 条</strong></span>
          <span><small>Kimi Partial</small><strong>{preset.runtime.kimi_partial_mode ? '随模型适配启用' : '关闭'}</strong></span>
          <span><small>格式补全</small><strong>{preset.runtime.format_completion.enabled ? '可通过请求开启' : '关闭'}</strong></span>
        </section>
      )}

      <div className="group-stack">
        {preset.panel.groups.map((group) => (
          <section className="setting-group" key={group.id}>
            <header>
              <div>
                <h3>{group.label}</h3>
                {group.description && <p>{group.description}</p>}
              </div>
              <span className="mode-pill">{group.mode === 'single' ? '单选' : '多选'}</span>
            </header>
            <div className="option-grid">
              {group.options.map((option) => {
                const variable = option.type === 'var_input' || option.type === 'global_var_input';
                if (variable) {
                  return (
                    <label className="variable-card" key={`${group.id}-${option.variable_id}`}>
                      <span><strong>{option.label}</strong>{option.description && <small>{option.description}</small>}</span>
                      <input
                        value={settings.variables[option.variable_id ?? ''] ?? ''}
                        placeholder="输入变量值"
                        onChange={(event) => setSettings((current) => ({
                          ...current,
                          variables: { ...current.variables, [option.variable_id ?? '']: event.target.value },
                        }))}
                      />
                    </label>
                  );
                }
                const selected = (settings.selections[group.id] ?? []).includes(option.id);
                return (
                  <button
                    type="button"
                    className={`option-card ${selected ? 'is-selected' : ''}`}
                    key={`${group.id}-${option.id}`}
                    onClick={() => choose(group, option.id)}
                  >
                    <span className="choice-indicator">{selected && <CheckIcon />}</span>
                    <span><strong>{option.label}</strong>{option.description && <small>{option.description}</small>}</span>
                  </button>
                );
              })}
            </div>
          </section>
        ))}
      </div>

      <div className="sticky-save">
        <span>{changed ? '有尚未保存的面板修改' : `已保存 · revision ${preset.revision}`}</span>
        <button className="primary-button" type="button" disabled={!changed || busy} onClick={() => onSave(settings)}>
          {busy ? '保存中…' : '保存并应用'}
        </button>
      </div>
    </div>
  );
}
