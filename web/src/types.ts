export type PresetKind = 'tg' | 'v4';

export interface ConsoleSession {
  authenticated: boolean;
  username: string;
  expires_at: string;
}

export interface PresetSummary {
  id: string;
  name: string;
  kind: PresetKind;
  revision: number;
  active: boolean;
  created_at: string;
  updated_at: string;
}

export interface Prompt {
  identifier: string;
  name: string;
  role: string;
  content: string;
  marker?: boolean;
  system_prompt?: boolean;
  forbid_overrides?: boolean;
  injection_position?: number;
  injection_depth?: number;
  injection_order?: number;
  triggers?: string[];
}

export interface PromptOrderItem {
  identifier: string;
  enabled: boolean;
}

export interface PromptOrder {
  character_id: unknown;
  order: PromptOrderItem[];
}

export interface PresetDocument {
  prompts: Prompt[];
  prompt_order: PromptOrder[];
  extensions?: unknown;
  [key: string]: unknown;
}

export interface PresetSettings {
  selections: Record<string, string[]>;
  variables: Record<string, string>;
}

export interface PanelOption {
  id: string;
  label: string;
  description?: string;
  type?: string;
  variable_id?: string;
  selected?: boolean;
  value?: string;
}

export interface PanelGroup {
  id: string;
  label: string;
  description?: string;
  mode: 'single' | 'multiple' | string;
  options: PanelOption[];
}

export interface PanelDefinition {
  title: string;
  description?: string;
  stats?: Array<{ label: string; value: string }>;
  groups: PanelGroup[];
}

export interface PresetDetail extends PresetSummary {
  document: PresetDocument;
  settings: PresetSettings;
  panel: PanelDefinition;
  runtime: {
    stop_strings?: string[];
    kimi_partial_mode: boolean;
    format_completion: {
      enabled: boolean;
      prompt: string;
      intercept_tail: boolean;
      intercept_pattern: string;
      insert_pattern: string;
    };
    summary?: unknown;
  };
	regex_scripts: RegexScript[];
}

export interface RegexScript {
	id: string;
	scriptName: string;
	findRegex: string;
	replaceString: string;
	trimStrings: string[];
	placement: number[];
	disabled: boolean;
	markdownOnly: boolean;
	promptOnly: boolean;
	runOnEdit: boolean;
	substituteRegex: number;
	minDepth: number | null;
	maxDepth: number | null;
}

export interface Upstream {
  id: string;
  name: string;
  model_alias: string;
  base_url: string;
  api_key_set: boolean;
  upstream_model: string;
  preset_id?: string;
  protocol: string;
  timeout_seconds: number;
  headers: Record<string, string>;
	expose_all_models: boolean;
	models: UpstreamModel[];
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface UpstreamInput {
  name: string;
  model_alias: string;
  base_url: string;
  api_key: string;
  upstream_model: string;
  preset_id: string;
  protocol: string;
  timeout_seconds: number;
  headers: Record<string, string>;
	expose_all_models: boolean;
	models: UpstreamModel[];
  enabled: boolean;
}

export interface RegexPreviewInput {
	regex_scripts: RegexScript[];
	input: string;
	placement: number;
	is_prompt: boolean;
	is_markdown: boolean;
	is_edit: boolean;
	depth: number;
	user?: string;
	character?: string;
}

export interface UpstreamModel {
  id: string;
  name?: string;
  owned_by?: string;
}

export interface GatewayConfig {
  api_key: string;
}

export interface DebugRecord {
  id: string;
  preset_id: string;
  preset_revision: number;
  model: string;
  conversation_id?: string;
  request?: unknown;
  stages?: Array<{ name: string; before?: unknown; after?: unknown; note?: string }>;
  upstream_status?: number;
  error?: string;
  duration_ms: number;
  created_at: string;
}
