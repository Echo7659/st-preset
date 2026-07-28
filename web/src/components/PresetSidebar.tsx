import { useRef } from 'react';
import type { PresetSummary } from '../types';
import { CheckIcon, ChevronIcon, UploadIcon } from './Icons';

interface Props {
  presets: PresetSummary[];
  selectedID?: string;
  busy: boolean;
  onSelect: (id: string) => void;
  onImport: (file: File) => void;
}

export function PresetSidebar({ presets, selectedID, busy, onSelect, onImport }: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  return (
    <aside className="preset-sidebar">
      <div className="sidebar-heading">
        <span>预设库</span>
        <span className="count-pill">{presets.length}</span>
      </div>
      <div className="preset-list">
        {presets.map((preset) => (
          <button
            type="button"
            key={preset.id}
            className={`preset-row ${selectedID === preset.id ? 'is-selected' : ''}`}
            onClick={() => onSelect(preset.id)}
          >
            <span className={`kind-mark kind-${preset.kind}`}>{preset.kind.toUpperCase()}</span>
            <span className="preset-row-copy">
              <strong>{preset.name}</strong>
              <small>revision {preset.revision}</small>
            </span>
            {preset.active ? <span className="active-dot" title="当前启用"><CheckIcon /></span> : <ChevronIcon className="row-chevron" />}
          </button>
        ))}
        {presets.length === 0 && <div className="sidebar-empty">尚未导入预设</div>}
      </div>
      <button className="import-button" type="button" disabled={busy} onClick={() => inputRef.current?.click()}>
        <UploadIcon />
        <span>{busy ? '正在导入…' : '导入 TG / v4 JSON'}</span>
      </button>
      <input
        ref={inputRef}
        type="file"
        accept="application/json,.json"
        hidden
        onChange={(event) => {
          const file = event.target.files?.[0];
          if (file) onImport(file);
          event.target.value = '';
        }}
      />
    </aside>
  );
}
