# TG/v4 独立预设中间件设计

## 1. 目标

构建一个不依赖 SillyTavern 的内部中间件，完整支持当前工作区中的 `TG.json` 和 `v4.json`。

中间件需要提供：

- React 管理界面，用于导入、导出、启用、切换和编辑预设。
- 每个预设独立的设置面板。TG 和 v4 的面板由各自适配器实现，不定义任意 SillyTavern 预设的通用兼容承诺。
- 上游 AI 配置和模型别名管理。
- OpenAI 兼容的 `/v1/models` 和 `/v1/chat/completions` 接口。
- 在调用上游 AI 前，根据当前预设状态编译提示词、宏、变量、聊天历史和模型适配设置。
- 对普通响应和 SSE 流式响应执行预设要求的响应处理。

预设文件及其内嵌脚本按可信内部数据处理，不建立任意第三方脚本的安全沙箱。

## 2. 已确认约束

- 后端使用 Go。
- 前端使用 React 和 TypeScript。
- 最终运行时不依赖 SillyTavern、Tavern Helper 或浏览器自动化。
- 第一版只保证 `TG.json` 和 `v4.json`。
- 可以转换和修改导入后的预设数据，但保留用户导入的原始文件。
- 不编写自动化测试；开发完成后只执行后端和前端构建检查，由用户进行功能测试。
- 目标运行环境是 macOS Apple silicon，同时避免不必要的平台绑定。

## 3. 不在范围内

- 自动兼容任意未来的 SillyTavern 预设或 Tavern Helper 脚本。
- 复刻 SillyTavern 的聊天客户端、角色卡管理、插件市场、主题和多用户系统。
- 执行导入预设中的原始 Tavern Helper JavaScript。
- 为外部不可信用户提供多租户隔离。
- 在第一版中提供 OpenAI Responses API、Assistants API 或图像生成接口。
- 把预设中的 Markdown/HTML 美化内容注入外部客户端界面。中间件保留这些规则并提供预览，但外部聊天客户端是否渲染 HTML 由客户端决定。
- 复刻 TG 回复中“行动选项”等可点击聊天卡片。中间件返回原始模型正文，不控制外部聊天客户端的输入框和发送按钮。

## 4. 方案选择

### 4.1 采用方案

采用“独立核心 + 两个显式预设适配器”：

- 通用核心负责 OpenAI 协议、上游请求、预设持久化、提示词排序、变量、宏、正则、流式传输和调试记录。
- `TGAdapter` 负责 TG 面板的业务规则和 TG 特有的提示词组合。
- `V4Adapter` 负责 v4 面板、消息压缩、总结、格式补全、思维内容处理和模型预填充。

该方案不执行原始脚本，而是把脚本表达的行为迁移为可维护的 Go 处理器和 React 组件。

### 4.2 未采用方案

| 方案 | 未采用原因 |
|---|---|
| 模拟 SillyTavern/Tavern Helper API | 需要复刻大量 DOM、事件和插件 API，仍然无法保证所有隐式行为。 |
| 直接运行预设内嵌 JavaScript | 后端、前端状态和生命周期难以统一，运行结果依赖原始页面结构。 |
| 只拼接启用提示词 | 无法支持变量副作用、聊天历史位置、正则、v4 消息处理和二次生成。 |

## 5. 总体架构

```text
OpenAI 客户端
    │
    ▼
Go HTTP Server
    ├── OpenAI API
    ├── Admin API
    ├── Preset Registry
    ├── Conversation Store
    ├── Prompt Compiler
    ├── Macro Runtime
    ├── JavaScript-compatible Regex Runtime
    ├── TG Adapter
    ├── v4 Adapter
    ├── Upstream Router
    └── Debug Recorder
             │
             ▼
        上游 AI 服务

React Admin UI
    ├── 预设列表和导入
    ├── 通用提示词编辑器
    ├── TG 设置面板
    ├── v4 设置/总结/Debug 面板
    ├── 上游配置
    └── 请求调试详情
```

React 构建产物嵌入 Go 二进制。生产运行只需要启动一个 Go 进程。

## 6. 后端组件

### 6.1 HTTP Server

HTTP Server 负责静态资源、管理 API 和 OpenAI 兼容接口。

默认监听 `127.0.0.1:8080`，允许通过命令行参数或环境变量修改地址、端口和数据目录。

### 6.2 Preset Registry

Preset Registry 保存：

- 原始导入 JSON。
- 规范化后的提示词、排序和生成参数。
- 预设类型：`tg` 或 `v4`。
- 当前设置面板状态。
- 预设版本号和修改时间。
- 是否为默认启用预设。

导入时通过结构特征识别 TG 和 v4。无法识别的预设返回明确错误，不进入运行状态。

### 6.3 Prompt Compiler

Prompt Compiler 负责把 OpenAI 请求转换成最终上游消息：

1. 取得一次不可变的预设快照。
2. 读取 `prompt_order`，按顺序筛选启用条目。
3. 处理 `chatHistory` 和其他 marker。
4. 保留提示词定义的 `system`、`user` 和 `assistant` 角色。
5. 按顺序解析宏，并记录变量副作用。
6. 应用预设适配器的请求前处理。
7. 对历史消息执行 `promptOnly` 正则。
8. 计算生成参数并生成最终上游请求。

TG 和 v4 当前均以 relative prompt 为主，但内部模型保留 injection position、depth 和 order 字段，避免编辑后丢失信息。

### 6.4 Macro Runtime

第一版实现两份预设实际使用的宏：

- `user`
- `char`
- `charIfNotGroup`
- `lastUserMessage`
- `random`
- `setvar`
- `getvar`
- `addvar`
- `getglobalvar`
- 注释宏

宏按最终提示词顺序串行执行。会话变量修改在一次请求成功编译后提交；编译失败不写入持久化状态。

`random` 每次编译重新选择，行为与两份预设当前用法一致。

### 6.5 Regex Runtime

Go 标准正则不支持两份预设需要的完整 JavaScript 正则语义。后端使用 Go 内嵌的 ECMAScript 运行时执行正则解析和替换，保留：

- JavaScript flags。
- 捕获组和命名捕获组。
- `$0`、`$1` 和 `$<name>` 替换。
- `trimStrings`。
- `minDepth` 和 `maxDepth`。
- `promptOnly`、`markdownOnly` 和 placement。
- 替换字符串中的宏。

TG 的 `regex_scripts` 和 `SPreset.RegexBinding.regexes` 使用相同 ID 但字段存在冲突。迁移器以 `extensions.regex_scripts` 为运行时主版本，同时把 SPreset 副本保存在兼容信息中供人工对照。该决定可以在用户手动测试后调整。

### 6.6 Conversation Store

Conversation Store 保存：

- 会话 ID。
- 绑定的预设和预设版本。
- 原始消息。
- 隐藏状态和总结消息。
- 会话变量。
- v4 格式补全和二次生成状态。

客户端可以通过 `X-Conversation-ID` 指定会话。没有该 header 时，本次请求按无状态模式处理，不跨请求保存聊天历史和局部变量。

无论是否使用有状态模式，本次请求携带的 `messages` 都是当前聊天内容的权威快照。Conversation Store 只保存隐藏状态、总结关联、变量和响应镜像，不把已存消息再次叠加到客户端消息上。存储层通过消息顺序和内容摘要关联重复提交的楼层。

### 6.7 Upstream Router

上游配置包含：

- 配置名称。
- 对外模型别名。
- 上游 Base URL。
- API Key。
- 上游模型名。
- 协议类型。
- 超时。
- 可选附加 header。

第一版支持 OpenAI-compatible、Gemini-compatible、DeepSeek-compatible、Kimi-compatible 和混元-compatible 配置。协议差异由上游适配器处理，外部接口保持 OpenAI Chat Completions 格式。

### 6.8 Debug Recorder

每个请求保存有限数量的调试记录：

- 原始 OpenAI 请求。
- 选中的预设及版本。
- 启用提示词列表。
- 宏展开前后内容。
- 正则处理前后内容。
- 消息压缩前后内容。
- 最终上游请求。
- 上游状态码、错误和耗时。
- 二次生成记录。

调试记录不作为聊天历史的事实来源。

## 7. TG 适配器

TG 适配器迁移 `悬浮窗` 脚本表达的业务规则，不保留其对 SillyTavern DOM 的依赖。

React 面板需要支持脚本中已经存在的设置项，包括：

- 字数档位。
- 对话方式。
- 抢话方式。
- 人称和小说创作视角。
- 转述设置。
- 文风和其他独立开关。
- 剧情推进速度。
- 大总结切换。
- 根据提示词名称或关键词批量启用和关闭条目。

所有规则在导入时转换为明确的 prompt identifier 集合。名称和关键词只用于迁移，不作为运行时主键。

TG 的 `防奶人` 脚本只检查预设正则是否包含 `V1.1.3`，迁移后在 TG 设置页显示相同的兼容状态，不进入请求流水线。Markdown 美化正则保留在预设数据中并提供预览，但不修改 OpenAI API 返回正文；影响后续 AI 输入的 `promptOnly` 正则照常执行。

## 8. v4 适配器

### 8.1 预设修改面板

v4 面板读取预设内的 `data.groups`，支持：

- single 和 multiple 分组。
- 显式 enable、disable 和 effect。
- `between` 动态范围。
- chat variable input。
- global variable input。
- 模型思考格式检查。
- 设置导入和导出。

面板展示 11 组、50 个动态选项和 2 个变量输入，并以 identifier 保存最终状态。

### 8.2 消息处理

迁移“梦鲸思客消息处理”的以下行为：

- 相邻同角色消息压缩。
- 可选将聊天历史压缩为单个 user 消息。
- 为 user、assistant 和 system 内容添加预设前后缀。
- 深度消息分区。
- 停止字符串处理。

世界书缓存和 SillyTavern 蓝灯/绿灯扫描依赖不属于 OpenAI 请求的数据。第一版仅在请求通过扩展字段提供 `world_info` 时执行世界书条目处理；没有该字段时该阶段为空操作。

### 8.3 格式补全

当响应缺少预设要求的尾部格式时，适配器可以发起第二次上游生成：

- 保存第一次生成结果。
- 使用预设中的补全提示词发起第二次请求。
- 从 `<dream_append_format>` 中提取内容。
- 按配置位置合并回第一次结果。
- 第二次生成失败时返回第一次结果，并在 Debug 中记录失败。

### 8.4 思维内容和模型预填充

- 按 v4 配置提取或移动思维内容。
- Kimi 模式在满足条件时为末尾 assistant 消息增加 partial 语义。
- Gemini、DeepSeek、混元、Kimi 和其他模型选择会更新对应提示词和预填充项。
- 工具调用或结构化输出请求不启用 Kimi partial。

### 8.5 总结和 Debug

总结页依赖 `X-Conversation-ID`：

- 扫描和标记总结消息。
- 记录总结楼层。
- 按 hide rules 决定发送给上游的楼层。
- 支持手动触发总结生成。
- 展示楼层数量和隐藏状态。

Debug 页读取后端 Debug Recorder，不依赖浏览器 IndexedDB。

## 9. OpenAI 兼容接口

### 9.1 `GET /v1/models`

返回已启用的上游模型别名。

### 9.2 `POST /v1/chat/completions`

支持：

- `model`
- `messages`
- `stream`
- 常用采样参数。
- stop。
- tools 和 tool choice 透传。
- 文本和标准 OpenAI 多模态消息透传。
- OpenAI 风格错误结构。
- SSE `[DONE]` 结束帧。

可选内部 header：

- `X-Preset-ID`：选择预设，未提供时使用默认预设。
- `X-Conversation-ID`：启用有状态会话。
- `X-Preset-User`：覆盖 `{{user}}`。
- `X-Preset-Character`：覆盖 `{{char}}`。

请求体允许一个可选的 `preset_context` 扩展对象。该对象在调用上游前移除，可以提供角色说明、Persona、Scenario 和 `world_info` 条目。未提供的动态 marker 解析为空字符串。

请求参数优先级：

1. 适配器为协议正确性强制设置的字段。
2. 客户端显式提供的生成参数。
3. 预设默认生成参数。
4. 上游配置默认值。

## 10. 管理 API

管理 API 使用 `/api/admin` 前缀：

- `GET /presets`
- `POST /presets/import`
- `GET /presets/{id}`
- `PUT /presets/{id}`
- `POST /presets/{id}/activate`
- `GET /presets/{id}/export`
- `GET /presets/{id}/settings`
- `PUT /presets/{id}/settings`
- `GET /presets/{id}/prompts`
- `PUT /presets/{id}/prompts`
- `GET /upstreams`
- `POST /upstreams`
- `PUT /upstreams/{id}`
- `DELETE /upstreams/{id}`
- `GET /conversations/{id}`
- `PUT /conversations/{id}/context`
- `POST /conversations/{id}/summarize`
- `GET /debug/requests`
- `GET /debug/requests/{id}`

## 11. React 管理界面

管理界面包含：

1. 预设库：导入、导出、激活、删除和查看兼容信息。
2. 通用提示词编辑器：开关、编辑、角色、排序和恢复。
3. TG 设置页：迁移后的 TG 专用设置面板。
4. v4 设置页：预设修改、总结和 Debug 三个页签。
5. 上游配置页：配置模型别名、URL、Key 和协议。
6. 请求调试页：查看每个处理阶段的差异。

删除操作需要二次确认。编辑提交失败时保留表单内容，不覆盖后端状态。

## 12. 持久化

使用 SQLite 保存配置和状态，使用纯 Go SQLite 驱动避免 CGO 依赖。

主要表：

- `presets`
- `preset_revisions`
- `preset_settings`
- `upstreams`
- `conversations`
- `conversation_messages`
- `variables`
- `debug_requests`

API Key 不返回给前端列表接口，只允许覆盖更新。数据库写入使用事务。

## 13. 错误处理

- 无法识别预设：返回 422，并给出识别失败原因。
- 找不到预设或模型：返回 OpenAI 风格 404。
- 宏或正则失败：返回 400，同时写入 Debug。
- 上游超时：返回 504。
- 上游 4xx/5xx：尽可能保留上游状态和错误正文。
- 流式处理中断：关闭 SSE，并保存中断原因。
- 格式补全失败：保留第一次响应，不让一次附加处理丢失正文。

## 14. 并发模型

- 每个请求使用不可变的预设 revision。
- 预设编辑不会影响已经开始的请求。
- 无状态请求之间不共享局部变量。
- 同一 `X-Conversation-ID` 的变量写入和总结操作串行化。
- 不同会话允许并行调用上游。

## 15. 构建和交付

项目采用以下结构：

```text
cmd/server/          Go 启动入口
internal/            后端领域和基础设施代码
web/                 React + TypeScript
presets/             TG/v4 规范化预设和迁移元数据
data/                默认运行数据目录，不提交运行数据
docs/                设计和使用说明
```

开发完成时执行：

- Go 格式化和编译。
- React production build。
- Go 嵌入前端资源后的最终编译。

按照用户要求，不添加和执行自动化测试。最终提供启动命令、管理界面地址、OpenAI Base URL 和手工测试清单。

## 16. 完成标准

- 可以导入当前 `TG.json` 和 `v4.json`。
- 两个预设都能显示各自独立的设置面板。
- 通用提示词编辑器可以开关、编辑和排序条目。
- 设置面板操作能够改变最终启用提示词。
- 可以配置至少一个上游模型并通过 `/v1/chat/completions` 调用。
- 普通响应和 SSE 流式响应均可返回。
- TG 的宏、变量和 promptOnly 正则进入请求流水线。
- v4 的模型适配、消息压缩、停止字符串、格式补全、总结和 Debug 可用。
- 运行时不需要 SillyTavern。
- Go 和 React production build 成功。
