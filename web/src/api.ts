import type {
	ConsoleSession,
  DebugRecord,
	GatewayConfig,
  PresetDetail,
  PresetDocument,
	PresetSettings,
	PresetSummary,
	RegexPreviewInput,
	RegexScript,
  Upstream,
  UpstreamInput,
	UpstreamModel,
} from './types';

interface ErrorEnvelope {
  error?: { message?: string };
}

export const consoleAuthExpiredEvent = 'st-preset:console-auth-expired';

export class ConsoleAuthRequiredError extends Error {}

async function request<T>(path: string, init?: RequestInit, notifyAuthExpired = true): Promise<T> {
  const response = await fetch(path, init);
  if (!response.ok) {
    let message = `请求失败（HTTP ${response.status}）`;
    try {
      const body = (await response.json()) as ErrorEnvelope;
      message = body.error?.message || message;
    } catch {
      // 非 JSON 错误正文不覆盖状态信息。
    }
		if (response.status === 401 && notifyAuthExpired && path.startsWith('/api/admin/')) {
			window.dispatchEvent(new Event(consoleAuthExpiredEvent));
			throw new ConsoleAuthRequiredError(message);
		}
    throw new Error(message);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export const api = {
  getConsoleSession(): Promise<ConsoleSession> {
    return request('/api/auth/session', undefined, false);
  },
  loginConsole(username: string, password: string): Promise<ConsoleSession> {
    return request('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    }, false);
  },
  logoutConsole(): Promise<void> {
    return request('/api/auth/logout', { method: 'POST' }, false);
  },
  async listPresets(): Promise<PresetSummary[]> {
    const result = await request<{ data: PresetSummary[] }>('/api/admin/presets');
    return result.data;
  },
  getPreset(id: string): Promise<PresetDetail> {
    return request(`/api/admin/presets/${encodeURIComponent(id)}`);
  },
  async importPreset(file: File): Promise<PresetDetail> {
    const form = new FormData();
    form.append('file', file);
    return request('/api/admin/presets/import', { method: 'POST', body: form });
  },
  activatePreset(id: string): Promise<void> {
    return request(`/api/admin/presets/${encodeURIComponent(id)}/activate`, { method: 'POST' });
  },
  deletePreset(id: string): Promise<void> {
    return request(`/api/admin/presets/${encodeURIComponent(id)}`, { method: 'DELETE' });
  },
	async exportPreset(id: string, name: string): Promise<void> {
		const document = await request<unknown>(`/api/admin/presets/${encodeURIComponent(id)}/export`);
		const blob = new Blob([JSON.stringify(document, null, 2)], { type: 'application/json' });
		const url = URL.createObjectURL(blob);
		const link = window.document.createElement('a');
		link.href = url;
		link.download = `${name}.json`;
		window.document.body.appendChild(link);
		link.click();
		link.remove();
		window.setTimeout(() => URL.revokeObjectURL(url), 0);
	},
  updateSettings(id: string, settings: PresetSettings): Promise<PresetDetail> {
    return request(`/api/admin/presets/${encodeURIComponent(id)}/settings`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(settings),
    });
  },
  updateDocument(id: string, document: PresetDocument): Promise<PresetDetail> {
    return request(`/api/admin/presets/${encodeURIComponent(id)}/document`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ document }),
    });
  },
	updateRegexScripts(id: string, scripts: RegexScript[]): Promise<PresetDetail> {
		return request(`/api/admin/presets/${encodeURIComponent(id)}/regex-scripts`, {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ regex_scripts: scripts }),
		});
	},
	async previewRegex(id: string, input: RegexPreviewInput): Promise<string> {
		const result = await request<{ output: string }>(`/api/admin/presets/${encodeURIComponent(id)}/regex-preview`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(input),
		});
		return result.output;
	},
  async listUpstreams(): Promise<Upstream[]> {
    const result = await request<{ data: Upstream[] }>('/api/admin/upstreams');
    return result.data;
  },
  saveUpstream(id: string | undefined, input: UpstreamInput): Promise<Upstream> {
    return request(id ? `/api/admin/upstreams/${encodeURIComponent(id)}` : '/api/admin/upstreams', {
      method: id ? 'PUT' : 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
    });
  },
  deleteUpstream(id: string): Promise<void> {
    return request(`/api/admin/upstreams/${encodeURIComponent(id)}`, { method: 'DELETE' });
  },
	async discoverModels(input: { id?: string; base_url: string; api_key: string; protocol: string; timeout_seconds: number; headers: Record<string, string> }): Promise<UpstreamModel[]> {
		const result = await request<{ data: UpstreamModel[] }>('/api/admin/upstreams/models', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(input),
		});
		return result.data;
	},
	getGatewayConfig(): Promise<GatewayConfig> {
		return request('/api/admin/gateway');
	},
	updateGatewayConfig(apiKey: string): Promise<GatewayConfig> {
		return request('/api/admin/gateway', {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify({ api_key: apiKey }),
		});
	},
  async listDebug(): Promise<DebugRecord[]> {
    const result = await request<{ data: DebugRecord[] }>('/api/admin/debug?limit=100');
    return result.data;
  },
  getDebug(id: string): Promise<DebugRecord> {
    return request(`/api/admin/debug/${encodeURIComponent(id)}`);
  },
};
