package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"stpreset/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// ModelConflictError 表示两个启用渠道发布了相同的外部模型 ID。
type ModelConflictError struct {
	ModelID      string
	ExistingName string
}

func (err *ModelConflictError) Error() string {
	return fmt.Sprintf("模型 %q 已由渠道 %q 发布", err.ModelID, err.ExistingName)
}

// Store 负责中间件配置、会话状态和调试记录的事务化持久化。
type Store struct {
	database *sql.DB
}

// Open 创建数据库文件并应用 schema。
func Open(dataDirectory string) (*Store, error) {
	if err := os.MkdirAll(dataDirectory, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	databasePath := filepath.Join(dataDirectory, "middleware.db")
	database, err := sql.Open("sqlite", databasePath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	database.SetMaxOpenConns(1)

	store := &Store{database: database}
	if err := store.migrate(context.Background()); err != nil {
		database.Close()
		return nil, err
	}
	return store, nil
}

// Close 关闭数据库连接。
func (store *Store) Close() error {
	return store.database.Close()
}

func (store *Store) migrate(ctx context.Context) error {
	const schema = `
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS presets (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL,
    revision INTEGER NOT NULL,
    active INTEGER NOT NULL DEFAULT 0,
    raw_json BLOB NOT NULL,
    normalized_json BLOB NOT NULL,
    settings_json BLOB NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS presets_single_active
ON presets(active) WHERE active = 1;

CREATE TABLE IF NOT EXISTS preset_revisions (
    preset_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    normalized_json BLOB NOT NULL,
    settings_json BLOB NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (preset_id, revision),
    FOREIGN KEY (preset_id) REFERENCES presets(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS upstreams (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    model_alias TEXT NOT NULL UNIQUE,
    base_url TEXT NOT NULL,
    api_key TEXT NOT NULL,
    upstream_model TEXT NOT NULL,
    preset_id TEXT NOT NULL DEFAULT '',
    protocol TEXT NOT NULL,
    timeout_seconds INTEGER NOT NULL,
    headers_json BLOB NOT NULL,
	expose_all_models INTEGER NOT NULL DEFAULT 0,
	models_json BLOB NOT NULL DEFAULT '[]',
    enabled INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS gateway_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS conversations (
    id TEXT PRIMARY KEY,
    preset_id TEXT NOT NULL,
    state_json BLOB NOT NULL,
    context_json BLOB NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS variables (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    values_json BLOB NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (scope, scope_id)
);

CREATE TABLE IF NOT EXISTS debug_requests (
    id TEXT PRIMARY KEY,
    preset_id TEXT NOT NULL,
    preset_revision INTEGER NOT NULL,
    model TEXT NOT NULL,
    conversation_id TEXT NOT NULL,
    request_json BLOB NOT NULL,
    stages_json BLOB NOT NULL,
    upstream_status INTEGER NOT NULL,
    error TEXT NOT NULL,
    duration_ms INTEGER NOT NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS debug_requests_created_at
ON debug_requests(created_at DESC);
`
	if _, err := store.database.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("apply sqlite schema: %w", err)
	}
	if err := store.ensureColumn(ctx, "upstreams", "preset_id", `ALTER TABLE upstreams ADD COLUMN preset_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if err := store.ensureColumn(ctx, "upstreams", "expose_all_models", `ALTER TABLE upstreams ADD COLUMN expose_all_models INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	if err := store.ensureColumn(ctx, "upstreams", "models_json", `ALTER TABLE upstreams ADD COLUMN models_json BLOB NOT NULL DEFAULT '[]'`); err != nil {
		return err
	}
	apiKey, err := generateGatewayAPIKey()
	if err != nil {
		return err
	}
	_, err = store.database.ExecContext(ctx, `
INSERT OR IGNORE INTO gateway_settings (key, value, updated_at) VALUES ('api_key', ?, ?)`, apiKey, formatTime(time.Now()))
	if err != nil {
		return fmt.Errorf("initialize gateway API key: %w", err)
	}
	return nil
}

func (store *Store) ensureColumn(ctx context.Context, table string, column string, statement string) error {
	rows, err := store.database.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var index int
		var name string
		var dataType string
		var notNull int
		var defaultValue any
		var primaryKey int
		if err := rows.Scan(&index, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if _, err := store.database.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("add %s.%s: %w", table, column, err)
	}
	return nil
}

func generateGatewayAPIKey() (string, error) {
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate gateway API key: %w", err)
	}
	return "sk-stp-" + hex.EncodeToString(random), nil
}

// InsertPreset 保存导入预设和第一个不可变 revision。
func (store *Store) InsertPreset(ctx context.Context, record domain.PresetRecord) error {
	transaction, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer transaction.Rollback()

	var activeCount int
	if err := transaction.QueryRowContext(ctx, `SELECT COUNT(*) FROM presets WHERE active = 1`).Scan(&activeCount); err != nil {
		return err
	}
	if activeCount == 0 {
		record.Active = true
	}

	_, err = transaction.ExecContext(ctx, `
INSERT INTO presets (
    id, name, kind, revision, active, raw_json, normalized_json, settings_json, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.ID,
		record.Name,
		string(record.Kind),
		record.Revision,
		boolInt(record.Active),
		[]byte(record.RawJSON),
		[]byte(record.NormalizedJSON),
		[]byte(record.SettingsJSON),
		formatTime(record.CreatedAt),
		formatTime(record.UpdatedAt),
	)
	if err != nil {
		return fmt.Errorf("insert preset: %w", err)
	}

	_, err = transaction.ExecContext(ctx, `
INSERT INTO preset_revisions (preset_id, revision, normalized_json, settings_json, created_at)
VALUES (?, ?, ?, ?, ?)`,
		record.ID,
		record.Revision,
		[]byte(record.NormalizedJSON),
		[]byte(record.SettingsJSON),
		formatTime(record.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("insert preset revision: %w", err)
	}
	return transaction.Commit()
}

// ListPresets 返回全部预设，不包含原始正文。
func (store *Store) ListPresets(ctx context.Context) ([]domain.PresetRecord, error) {
	rows, err := store.database.QueryContext(ctx, `
SELECT id, name, kind, revision, active, created_at, updated_at
FROM presets ORDER BY active DESC, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]domain.PresetRecord, 0)
	for rows.Next() {
		var record domain.PresetRecord
		var kind string
		var active int
		var createdAt string
		var updatedAt string
		if err := rows.Scan(&record.ID, &record.Name, &kind, &record.Revision, &active, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		record.Kind = domain.PresetKind(kind)
		record.Active = active == 1
		record.CreatedAt = parseTime(createdAt)
		record.UpdatedAt = parseTime(updatedAt)
		records = append(records, record)
	}
	return records, rows.Err()
}

// GetPreset 返回包含规范化数据和设置的预设。
func (store *Store) GetPreset(ctx context.Context, id string) (domain.PresetRecord, error) {
	row := store.database.QueryRowContext(ctx, `
SELECT id, name, kind, revision, active, raw_json, normalized_json, settings_json, created_at, updated_at
FROM presets WHERE id = ?`, id)
	return scanPreset(row)
}

// GetActivePreset 返回当前默认预设。
func (store *Store) GetActivePreset(ctx context.Context) (domain.PresetRecord, error) {
	row := store.database.QueryRowContext(ctx, `
SELECT id, name, kind, revision, active, raw_json, normalized_json, settings_json, created_at, updated_at
FROM presets WHERE active = 1 LIMIT 1`)
	return scanPreset(row)
}

// ActivatePreset 原子切换默认预设。
func (store *Store) ActivatePreset(ctx context.Context, id string) error {
	transaction, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer transaction.Rollback()

	var count int
	if err := transaction.QueryRowContext(ctx, `SELECT COUNT(*) FROM presets WHERE id = ?`, id).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	if _, err := transaction.ExecContext(ctx, `UPDATE presets SET active = 0 WHERE active = 1`); err != nil {
		return err
	}
	if _, err := transaction.ExecContext(ctx, `UPDATE presets SET active = 1, updated_at = ? WHERE id = ?`, formatTime(time.Now()), id); err != nil {
		return err
	}
	return transaction.Commit()
}

// UpdatePreset 保存新的规范化数据和设置，并生成 revision。
func (store *Store) UpdatePreset(ctx context.Context, id string, document domain.PresetDocument, settings domain.PresetSettings) (domain.PresetRecord, error) {
	normalizedJSON, err := json.Marshal(document)
	if err != nil {
		return domain.PresetRecord{}, err
	}
	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		return domain.PresetRecord{}, err
	}

	transaction, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return domain.PresetRecord{}, err
	}
	defer transaction.Rollback()

	var revision int64
	if err := transaction.QueryRowContext(ctx, `SELECT revision FROM presets WHERE id = ?`, id).Scan(&revision); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.PresetRecord{}, ErrNotFound
		}
		return domain.PresetRecord{}, err
	}
	revision++
	now := time.Now()

	if _, err := transaction.ExecContext(ctx, `
UPDATE presets
SET revision = ?, normalized_json = ?, settings_json = ?, updated_at = ?
WHERE id = ?`, revision, normalizedJSON, settingsJSON, formatTime(now), id); err != nil {
		return domain.PresetRecord{}, err
	}
	if _, err := transaction.ExecContext(ctx, `
INSERT INTO preset_revisions (preset_id, revision, normalized_json, settings_json, created_at)
VALUES (?, ?, ?, ?, ?)`, id, revision, normalizedJSON, settingsJSON, formatTime(now)); err != nil {
		return domain.PresetRecord{}, err
	}
	if err := transaction.Commit(); err != nil {
		return domain.PresetRecord{}, err
	}
	return store.GetPreset(ctx, id)
}

// DeletePreset 删除非活动预设及其 revisions。
func (store *Store) DeletePreset(ctx context.Context, id string) error {
	transaction, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	if _, err := transaction.ExecContext(ctx, `UPDATE upstreams SET preset_id = '', updated_at = ? WHERE preset_id = ?`, formatTime(time.Now()), id); err != nil {
		return err
	}
	result, err := transaction.ExecContext(ctx, `DELETE FROM presets WHERE id = ? AND active = 0`, id)
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return ErrNotFound
	}
	return transaction.Commit()
}

// ListUpstreams 返回上游配置，API Key 只返回是否已配置。
func (store *Store) ListUpstreams(ctx context.Context) ([]domain.Upstream, error) {
	rows, err := store.database.QueryContext(ctx, `
SELECT id, name, model_alias, base_url, api_key, upstream_model, preset_id, protocol, timeout_seconds,
       headers_json, expose_all_models, models_json, enabled, created_at, updated_at
FROM upstreams ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Upstream, 0)
	for rows.Next() {
		item, err := scanUpstream(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetUpstreamByAlias 返回请求模型对应的上游配置。
func (store *Store) GetUpstreamByAlias(ctx context.Context, alias string) (domain.Upstream, error) {
	row := store.database.QueryRowContext(ctx, `
SELECT id, name, model_alias, base_url, api_key, upstream_model, preset_id, protocol, timeout_seconds,
       headers_json, expose_all_models, models_json, enabled, created_at, updated_at
FROM upstreams WHERE model_alias = ? AND expose_all_models = 0 AND enabled = 1`, alias)
	item, err := scanUpstream(row)
	if err == nil {
		return item, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return domain.Upstream{}, err
	}
	items, err := store.ListUpstreams(ctx)
	if err != nil {
		return domain.Upstream{}, err
	}
	for _, candidate := range items {
		if !candidate.Enabled || !candidate.ExposeAllModels {
			continue
		}
		for _, model := range candidate.Models {
			if model.ID == alias {
				candidate.UpstreamModel = alias
				return candidate, nil
			}
		}
	}
	return domain.Upstream{}, ErrNotFound
}

// SaveUpstream 创建或更新上游配置。
func (store *Store) SaveUpstream(ctx context.Context, id string, input domain.UpstreamInput) (domain.Upstream, error) {
	if input.TimeoutSeconds <= 0 {
		input.TimeoutSeconds = 120
	}
	if input.Protocol == "" {
		input.Protocol = "openai"
	}
	if input.Headers == nil {
		input.Headers = map[string]string{}
	}
	input.Models = normalizeModels(input.Models)
	if input.ExposeAllModels {
		input.ModelAlias = "__channel__" + id
		input.UpstreamModel = ""
	}
	headersJSON, err := json.Marshal(input.Headers)
	if err != nil {
		return domain.Upstream{}, err
	}
	if input.PresetID != "" {
		var count int
		if err := store.database.QueryRowContext(ctx, `SELECT COUNT(*) FROM presets WHERE id = ?`, input.PresetID).Scan(&count); err != nil {
			return domain.Upstream{}, err
		}
		if count == 0 {
			return domain.Upstream{}, ErrNotFound
		}
	}
	if err := store.validatePublishedModels(ctx, id, input); err != nil {
		return domain.Upstream{}, err
	}
	modelsJSON, err := json.Marshal(input.Models)
	if err != nil {
		return domain.Upstream{}, err
	}

	now := time.Now()
	var existingKey string
	var createdAt string
	err = store.database.QueryRowContext(ctx, `SELECT api_key, created_at FROM upstreams WHERE id = ?`, id).Scan(&existingKey, &createdAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = store.database.ExecContext(ctx, `
INSERT INTO upstreams (
    id, name, model_alias, base_url, api_key, upstream_model, preset_id, protocol, timeout_seconds,
    headers_json, expose_all_models, models_json, enabled, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, input.Name, input.ModelAlias, strings.TrimRight(input.BaseURL, "/"), input.APIKey,
			input.UpstreamModel, input.PresetID, input.Protocol, input.TimeoutSeconds, headersJSON,
			boolInt(input.ExposeAllModels), modelsJSON, boolInt(input.Enabled),
			formatTime(now), formatTime(now),
		)
	case err != nil:
		return domain.Upstream{}, err
	default:
		apiKey := input.APIKey
		if apiKey == "" {
			apiKey = existingKey
		}
		_, err = store.database.ExecContext(ctx, `
UPDATE upstreams
SET name = ?, model_alias = ?, base_url = ?, api_key = ?, upstream_model = ?, preset_id = ?, protocol = ?,
    timeout_seconds = ?, headers_json = ?, expose_all_models = ?, models_json = ?, enabled = ?, updated_at = ?
WHERE id = ?`,
			input.Name, input.ModelAlias, strings.TrimRight(input.BaseURL, "/"), apiKey, input.UpstreamModel,
			input.PresetID, input.Protocol, input.TimeoutSeconds, headersJSON, boolInt(input.ExposeAllModels),
			modelsJSON, boolInt(input.Enabled), formatTime(now), id,
		)
	}
	if err != nil {
		return domain.Upstream{}, err
	}
	return store.getUpstreamByID(ctx, id)
}

func (store *Store) validatePublishedModels(ctx context.Context, id string, input domain.UpstreamInput) error {
	if !input.Enabled {
		return nil
	}
	requested := publishedModelIDs(input.ModelAlias, input.ExposeAllModels, input.Models)
	if len(requested) == 0 {
		return fmt.Errorf("启用的渠道必须至少发布一个模型")
	}
	items, err := store.ListUpstreams(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.ID == id || !item.Enabled {
			continue
		}
		existing := publishedModelIDs(item.ModelAlias, item.ExposeAllModels, item.Models)
		for modelID := range requested {
			if _, conflict := existing[modelID]; conflict {
				return &ModelConflictError{ModelID: modelID, ExistingName: item.Name}
			}
		}
	}
	return nil
}

func publishedModelIDs(alias string, exposeAll bool, models []domain.UpstreamModel) map[string]struct{} {
	result := map[string]struct{}{}
	if !exposeAll {
		if alias = strings.TrimSpace(alias); alias != "" {
			result[alias] = struct{}{}
		}
		return result
	}
	for _, model := range models {
		if id := strings.TrimSpace(model.ID); id != "" {
			result[id] = struct{}{}
		}
	}
	return result
}

func normalizeModels(models []domain.UpstreamModel) []domain.UpstreamModel {
	result := make([]domain.UpstreamModel, 0, len(models))
	seen := map[string]struct{}{}
	for _, model := range models {
		model.ID = strings.TrimSpace(model.ID)
		if model.ID == "" {
			continue
		}
		if _, exists := seen[model.ID]; exists {
			continue
		}
		seen[model.ID] = struct{}{}
		result = append(result, model)
	}
	return result
}

// DeleteUpstream 删除上游配置。
func (store *Store) DeleteUpstream(ctx context.Context, id string) error {
	result, err := store.database.ExecContext(ctx, `DELETE FROM upstreams WHERE id = ?`, id)
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func (store *Store) getUpstreamByID(ctx context.Context, id string) (domain.Upstream, error) {
	row := store.database.QueryRowContext(ctx, `
SELECT id, name, model_alias, base_url, api_key, upstream_model, preset_id, protocol, timeout_seconds,
       headers_json, expose_all_models, models_json, enabled, created_at, updated_at
FROM upstreams WHERE id = ?`, id)
	return scanUpstream(row)
}

// GetUpstream 返回管理端指定的上游配置，包含内部调用所需的 API Key。
func (store *Store) GetUpstream(ctx context.Context, id string) (domain.Upstream, error) {
	return store.getUpstreamByID(ctx, id)
}

// GetGatewayConfig 返回外部 OpenAI 接口当前使用的 API Key。
func (store *Store) GetGatewayConfig(ctx context.Context) (domain.GatewayConfig, error) {
	var configuration domain.GatewayConfig
	if err := store.database.QueryRowContext(ctx, `SELECT value FROM gateway_settings WHERE key = 'api_key'`).Scan(&configuration.APIKey); err != nil {
		return domain.GatewayConfig{}, err
	}
	return configuration, nil
}

// SaveGatewayConfig 更新外部 OpenAI 接口的 API Key。
func (store *Store) SaveGatewayConfig(ctx context.Context, input domain.GatewayConfigInput) (domain.GatewayConfig, error) {
	apiKey := strings.TrimSpace(input.APIKey)
	if apiKey == "" {
		var err error
		apiKey, err = generateGatewayAPIKey()
		if err != nil {
			return domain.GatewayConfig{}, err
		}
	}
	_, err := store.database.ExecContext(ctx, `
UPDATE gateway_settings SET value = ?, updated_at = ? WHERE key = 'api_key'`, apiKey, formatTime(time.Now()))
	if err != nil {
		return domain.GatewayConfig{}, err
	}
	return domain.GatewayConfig{APIKey: apiKey}, nil
}

// SaveDebugRecord 保存请求处理轨迹，并只保留最近 200 条。
func (store *Store) SaveDebugRecord(ctx context.Context, record domain.DebugRecord) error {
	stagesJSON, err := json.Marshal(record.Stages)
	if err != nil {
		return err
	}
	transaction, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer transaction.Rollback()

	_, err = transaction.ExecContext(ctx, `
INSERT INTO debug_requests (
    id, preset_id, preset_revision, model, conversation_id, request_json, stages_json,
    upstream_status, error, duration_ms, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.ID, record.PresetID, record.PresetRevision, record.Model, record.ConversationID,
		[]byte(record.RequestJSON), stagesJSON, record.UpstreamStatus, record.Error,
		record.DurationMS, formatTime(record.CreatedAt),
	)
	if err != nil {
		return err
	}
	_, err = transaction.ExecContext(ctx, `
DELETE FROM debug_requests
WHERE id NOT IN (SELECT id FROM debug_requests ORDER BY created_at DESC LIMIT 200)`)
	if err != nil {
		return err
	}
	return transaction.Commit()
}

// ListDebugRecords 返回最近的调试记录摘要。
func (store *Store) ListDebugRecords(ctx context.Context, limit int) ([]domain.DebugRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := store.database.QueryContext(ctx, `
SELECT id, preset_id, preset_revision, model, conversation_id, upstream_status, error, duration_ms, created_at
FROM debug_requests ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.DebugRecord, 0)
	for rows.Next() {
		var item domain.DebugRecord
		var createdAt string
		if err := rows.Scan(
			&item.ID, &item.PresetID, &item.PresetRevision, &item.Model, &item.ConversationID,
			&item.UpstreamStatus, &item.Error, &item.DurationMS, &createdAt,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = parseTime(createdAt)
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetDebugRecord 返回完整调试记录。
func (store *Store) GetDebugRecord(ctx context.Context, id string) (domain.DebugRecord, error) {
	row := store.database.QueryRowContext(ctx, `
SELECT id, preset_id, preset_revision, model, conversation_id, request_json, stages_json,
       upstream_status, error, duration_ms, created_at
FROM debug_requests WHERE id = ?`, id)
	var item domain.DebugRecord
	var stagesJSON []byte
	var createdAt string
	if err := row.Scan(
		&item.ID, &item.PresetID, &item.PresetRevision, &item.Model, &item.ConversationID,
		&item.RequestJSON, &stagesJSON, &item.UpstreamStatus, &item.Error, &item.DurationMS, &createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.DebugRecord{}, ErrNotFound
		}
		return domain.DebugRecord{}, err
	}
	if err := json.Unmarshal(stagesJSON, &item.Stages); err != nil {
		return domain.DebugRecord{}, err
	}
	item.CreatedAt = parseTime(createdAt)
	return item, nil
}

// GetVariables 返回指定作用域变量，不存在时返回空对象。
func (store *Store) GetVariables(ctx context.Context, scope string, scopeID string) (map[string]string, error) {
	row := store.database.QueryRowContext(ctx, `SELECT values_json FROM variables WHERE scope = ? AND scope_id = ?`, scope, scopeID)
	var raw []byte
	if err := row.Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	values := map[string]string{}
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	return values, nil
}

// SaveVariables 原子覆盖指定作用域变量。
func (store *Store) SaveVariables(ctx context.Context, scope string, scopeID string, values map[string]string) error {
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	_, err = store.database.ExecContext(ctx, `
INSERT INTO variables (scope, scope_id, values_json, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(scope, scope_id) DO UPDATE SET values_json = excluded.values_json, updated_at = excluded.updated_at`,
		scope, scopeID, raw, formatTime(time.Now()),
	)
	return err
}

func scanPreset(scanner interface{ Scan(...any) error }) (domain.PresetRecord, error) {
	var record domain.PresetRecord
	var kind string
	var active int
	var rawJSON []byte
	var normalizedJSON []byte
	var settingsJSON []byte
	var createdAt string
	var updatedAt string
	err := scanner.Scan(
		&record.ID, &record.Name, &kind, &record.Revision, &active,
		&rawJSON, &normalizedJSON, &settingsJSON, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.PresetRecord{}, ErrNotFound
		}
		return domain.PresetRecord{}, err
	}
	record.Kind = domain.PresetKind(kind)
	record.Active = active == 1
	record.RawJSON = append(json.RawMessage(nil), rawJSON...)
	record.NormalizedJSON = append(json.RawMessage(nil), normalizedJSON...)
	record.SettingsJSON = append(json.RawMessage(nil), settingsJSON...)
	record.CreatedAt = parseTime(createdAt)
	record.UpdatedAt = parseTime(updatedAt)
	return record, nil
}

func scanUpstream(scanner interface{ Scan(...any) error }) (domain.Upstream, error) {
	var item domain.Upstream
	var headersJSON []byte
	var modelsJSON []byte
	var exposeAllModels int
	var enabled int
	var createdAt string
	var updatedAt string
	err := scanner.Scan(
		&item.ID, &item.Name, &item.ModelAlias, &item.BaseURL, &item.APIKey, &item.UpstreamModel,
		&item.PresetID, &item.Protocol, &item.TimeoutSeconds, &headersJSON, &exposeAllModels, &modelsJSON,
		&enabled, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Upstream{}, ErrNotFound
		}
		return domain.Upstream{}, err
	}
	item.APIKeySet = item.APIKey != ""
	item.Headers = map[string]string{}
	if err := json.Unmarshal(headersJSON, &item.Headers); err != nil {
		return domain.Upstream{}, err
	}
	item.Models = []domain.UpstreamModel{}
	if err := json.Unmarshal(modelsJSON, &item.Models); err != nil {
		return domain.Upstream{}, err
	}
	item.ExposeAllModels = exposeAllModels == 1
	if item.ExposeAllModels {
		item.ModelAlias = ""
	}
	item.Enabled = enabled == 1
	item.CreatedAt = parseTime(createdAt)
	item.UpdatedAt = parseTime(updatedAt)
	return item, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}
