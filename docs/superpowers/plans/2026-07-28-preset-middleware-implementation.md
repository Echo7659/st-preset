# TG/v4 预设中间件实现计划

## 阶段一：工程骨架

1. 创建 Go module 和服务入口。
2. 创建 React、TypeScript 和 Vite 工程。
3. 配置 Go `embed`，开发环境代理到 Vite，生产环境提供静态文件。
4. 增加统一配置、日志、JSON 响应和 OpenAI 错误模型。

交付条件：Go 和 React 空工程均可 production build。

## 阶段二：持久化和领域模型

1. 使用纯 Go SQLite 驱动创建 schema。
2. 建立 presets、revisions、settings、upstreams、conversations、variables 和 debug records repository。
3. 建立预设、提示词、排序、正则、上游和 OpenAI 请求领域模型。
4. 保存原始 JSON，同时生成不可变 revision。

交付条件：管理 API 可以创建和读取预设、上游及状态。

## 阶段三：预设导入

1. 解析 SillyTavern Chat Completion preset。
2. 通过提示词、扩展脚本和面板元数据识别 TG/v4。
3. 校验 identifier、prompt order 和扩展结构。
4. 生成 TG 和 v4 专用迁移元数据。
5. 提供导入、列表、详情、激活和导出 API。

交付条件：当前 `TG.json` 和 `v4.json` 均可导入并正确统计。

## 阶段四：提示词引擎

1. 按 prompt order 和 enabled 状态生成有序条目。
2. 处理 marker 和 chat history。
3. 实现 user、char、charIfNotGroup、lastUserMessage、random、setvar、getvar、addvar、getglobalvar 和注释宏。
4. 使用 goja 执行 JavaScript RegExp 和替换逻辑。
5. 实现 promptOnly、markdownOnly、placement 和 depth 条件。
6. 保存每个处理阶段的 Debug 快照。

交付条件：可以从一个预设和 OpenAI messages 生成最终上游 messages。

## 阶段五：OpenAI 网关

1. 实现上游配置 CRUD 和模型别名。
2. 实现 `GET /v1/models`。
3. 实现非流式 `POST /v1/chat/completions`。
4. 实现 SSE 流式透传、停止字符串和错误映射。
5. 实现 preset、conversation、user 和 character header。

交付条件：外部 OpenAI 客户端可以通过中间件调用上游。

## 阶段六：TG 适配器

1. 把悬浮窗中的提示词查找规则转换为 identifier 操作。
2. 生成 TG 专用设置 schema。
3. 实现设置读取、保存和批量开关。
4. 实现正则版本状态和 TG promptOnly 处理。

交付条件：TG 设置面板的每个选项都能改变启用提示词集合。

## 阶段七：v4 适配器

1. 解析 `data.groups` 和 between 范围。
2. 实现 single、multiple、变量输入和 effect。
3. 实现消息压缩、角色包装和停止字符串。
4. 实现 Kimi partial、模型预填充和思维内容处理。
5. 实现格式补全的第二次生成。
6. 实现有状态总结和 Debug 数据。

交付条件：v4 面板、消息处理、格式补全和总结均连接到真实请求流水线。

## 阶段八：React 管理界面

1. 实现应用框架、导航和 API client。
2. 实现预设库与导入。
3. 实现通用提示词编辑器。
4. 实现 TG 专用设置页。
5. 实现 v4 预设修改、总结和 Debug 页签。
6. 实现上游配置和全局请求调试页。

交付条件：所有后端管理能力都可以通过浏览器操作。

## 阶段九：交付

1. 执行 Go 格式化。
2. 执行 React production build。
3. 执行包含静态资源的 Go build。
4. 编写 README、启动方式、接口示例和手工测试清单。

按照用户要求，不创建和执行自动化测试。
