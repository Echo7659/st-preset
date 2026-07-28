# TG / v4 预设中间件

这是一个不依赖 SillyTavern 的内部预设中间件，当前只支持仓库根目录中的 `TG.json` 和 `v4.json`。

中间件包含：

- Go HTTP 服务和 SQLite 持久化。
- React 管理界面。
- TG 专用设置规则。
- 从 v4 `data.groups` 动态生成的专用设置面板。
- 提示词开关、内容编辑、revision 和原始文件导出。
- SillyTavern 变量宏、预设正则编辑/预览、请求与响应正则处理。
- v4 消息压缩、角色包装、停止标记、Kimi Partial Mode、空正文思维提取和可选格式补全。
- OpenAI-compatible 模型列表、Chat Completions 和 SSE 流式响应。

## 启动

需要 Go 1.25 或更高版本。仓库已包含构建后的 React 静态资源，直接启动即可：

```bash
cd /Users/lee/Documents/st-preset
go run ./cmd/server
```

本机浏览器打开 [http://127.0.0.1:8080](http://127.0.0.1:8080)。服务默认监听 `0.0.0.0:8080`，局域网设备使用 `http://Mac的局域网IP:8080`。数据默认保存在 `data/middleware.db`。

自定义监听地址或数据目录：

```bash
go run ./cmd/server -listen 0.0.0.0:9000 -data ./runtime-data
```

也可以使用环境变量 `ST_PRESET_LISTEN` 和 `ST_PRESET_DATA`。

## Docker Compose 部署

服务器拉取源码后，在项目根目录执行：

```bash
docker compose up -d --build
```

Compose 会在服务器上构建 React 管理界面和 Go 服务。管理页面地址为 `http://服务器地址:8008/`，OpenAI-compatible Base URL 为 `http://服务器地址:8008/v1`。服务器防火墙或云平台安全组需要允许 TCP 8008 端口。

Web 控制台使用固定账号登录：

- 账号：`wscz`
- 密码：`wscz123.`，末尾英文句点属于密码

登录状态保持 7 天。服务重启后需要重新登录。控制台登录只保护管理页面和 `/api/admin/*`，不会改变 OpenAI-compatible 接口的 API Key 验证方式。

SQLite 数据库和全部运行配置保存在项目根目录的 `data` 目录。重新构建或删除容器不会删除该目录。

查看状态和日志：

```bash
docker compose ps
docker compose logs -f st-preset
```

拉取新代码并升级：

```bash
git pull
docker compose up -d --build --remove-orphans
```

停止服务但保留数据：

```bash
docker compose down
```

## 首次配置

1. 在“预设”页面导入 `TG.json` 或 `v4.json`。
2. 在预设自带的设置面板中选择模型适配、文风和其他条目，然后保存。
3. 在“正则脚本”页签检查预设自带脚本。TG 和 v4 导入后分别包含 12 和 27 条脚本。
4. 在“上游”页面创建配置，选择“单模型映射”或“发布渠道全部模型”。
5. 单模型模式使用模型别名；全部模型模式会发现上游模型并按原模型 ID 对外发布。
6. 为上游选择绑定预设。该渠道发布的全部模型都会应用绑定预设；未绑定时使用当前启用预设。
7. 复制“对外调用 API Key”。Docker 部署时将客户端 Base URL 配置为 `http://服务器地址:8008/v1`；本机直接运行时使用 `http://127.0.0.1:8080/v1`。

服务首次启动会自动生成一个 `sk-stp-...` API Key。`/v1/models`、`/models` 和 `/v1/chat/completions` 都要求使用 `Authorization: Bearer <API Key>` 或 `X-API-Key`。可以在上游页面修改或重新生成。

上游 Base URL 支持三种写法：

- 根地址，例如 `https://api.example.com`，中间件补充 `/v1/chat/completions`。
- 带版本路径，例如 `https://api.example.com/v1` 或 Gemini 的 `.../v1beta/openai`，中间件补充 `/chat/completions`。
- 完整的 `.../chat/completions` 地址，直接使用。

## OpenAI 接口

### 模型列表

```bash
curl http://127.0.0.1:8080/v1/models \
  -H 'Authorization: Bearer sk-stp-替换为管理页面显示的Key'
```

创建或编辑上游时，可以点击“获取模型”。中间件会根据 Base URL 自动请求其 `/models` 接口，复用已保存的上游 API Key 和附加 Headers。

- 单模型模式：外部 `/v1/models` 返回配置的模型别名。
- 全部模型模式：保存渠道时重新获取并保存模型快照，外部接口返回所有原始模型 ID。

两个已启用渠道不能发布相同的外部模型 ID。发生冲突时，管理接口会指出冲突模型和已有渠道。

## 预设正则脚本

“正则脚本”页签直接编辑预设的 `extensions.regex_scripts`，支持作用范围、消息深度、宏替换、启用状态、编辑时运行、`promptOnly` 和 `markdownOnly`。保存后会产生新的预设 revision，导出当前版本时包含修改后的脚本。

运行语义：

- `promptOnly` 在消息发送给上游 AI 前执行。
- 两个 only 均为 false 的普通脚本处理原始用户输入或 AI 输出，并会清洗 OpenAI 接口返回正文。
- `markdownOnly` 用于管理界面的格式显示预览，不向 API 正文注入 HTML/CSS。
- TG 没有普通 AI 输出正则时直接转发 SSE 正文，并移除上游 reasoning 字段。
- 当前 v4 的思考格式化脚本使用低延迟语义流：思维内容不会对外发送，正文边界出现后立即开始转发。
- 其他普通 AI 输出正则或被修改的 v4 思考规则会回退为完整缓冲，以保证跨 chunk 正则语义。

## 对话补全

```bash
curl http://127.0.0.1:8080/v1/chat/completions \
  -H 'Authorization: Bearer sk-stp-替换为管理页面显示的Key' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "preset-chat",
    "messages": [
      {"role": "user", "content": "你好"}
    ],
    "stream": false
  }'
```

请求优先使用 `X-Preset-ID` 或 `preset_context.preset_id` 显式指定的预设；否则使用模型上游绑定的预设；上游未绑定时使用管理界面中的当前预设。

### 预设上下文

`preset_context` 是中间件扩展字段，转发上游前会被删除：

```json
{
  "model": "preset-chat",
  "messages": [{"role": "user", "content": "继续"}],
  "preset_context": {
    "user": "玩家名",
    "character": "角色名",
    "persona": "玩家设定",
    "character_description": "角色描述",
    "scenario": "当前场景",
    "world_info_before": "角色定义前的世界信息",
    "world_info_after": "角色定义后的世界信息",
    "world_info": {
      "lora_constant": "v4 固定世界书内容",
      "lora_key": "v4 本轮触发的世界书内容"
    }
  }
}
```

使用 `X-Conversation-ID` 时，本地变量会按会话持久化；没有该 header 时请求保持无状态。全局变量按预设持久化。

### v4 格式补全

v4 的格式补全原脚本是手动操作。中间件通过请求扩展显式开启，并在第一次响应后自动执行第二次上游生成：

```json
{
  "model": "preset-chat",
  "messages": [{"role": "user", "content": "继续"}],
  "stream": false,
  "preset_context": {
    "format_completion": true
  }
}
```

格式补全与 `stream: true` 不能同时使用。第二次生成失败时保留第一次正文，并在 Debug 阶段中记录原因。

## 前端开发

修改 React 源码后重新构建：

```bash
cd /Users/lee/Documents/st-preset/web
npm install
npm run build
```

开发模式可以分别启动 Go 服务和 Vite：

```bash
cd /Users/lee/Documents/st-preset
go run ./cmd/server
```

另开一个终端：

```bash
cd /Users/lee/Documents/st-preset/web
npm run dev
```

Vite 页面地址是 [http://127.0.0.1:5173](http://127.0.0.1:5173)，`/api` 和 `/v1` 会代理到 Go 服务。

## 已知边界

- 只识别当前 TG 和 v4 的结构特征，不承诺兼容其他预设。
- 外部 OpenAI 客户端只负责消息和可选上下文；角色卡、世界书扫描和聊天 UI 不属于中间件。需要相关内容时通过 `preset_context` 传入。
- Markdown/HTML 美化正则不会改写 API 正文；普通 AI 输出正则和影响后续模型输入的 `promptOnly` 正则都会执行。
- v4 大总结由“输出模式”设置启用相应提示词。SillyTavern 中隐藏楼层等纯聊天界面行为不在中间件中执行。
- 流式接口当前按 OpenAI 单 choice 的常规响应处理；两份预设默认 `n=1`。

## 构建检查

按照当前项目约束不包含自动化测试。交付前使用以下命令做编译检查：

```bash
cd /Users/lee/Documents/st-preset/web
npm run build

cd /Users/lee/Documents/st-preset
gofmt -w cmd internal web
go build ./...
```
