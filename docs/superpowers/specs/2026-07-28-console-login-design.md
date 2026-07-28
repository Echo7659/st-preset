# Web 控制台登录设计

## 1. 目标

为 React 管理控制台和全部管理接口增加固定账号登录，避免未登录用户读取或修改预设、上游渠道、网关 API Key 和 Debug 信息。

固定凭据为：

- 账号：`wscz`
- 密码：`wscz123.`

密码末尾的英文句点是密码的一部分。

## 2. 保护范围

以下路径需要有效的控制台登录会话：

- `/api/admin/*`

以下路径不使用控制台会话：

- `/api/auth/login`
- `/api/auth/session`
- `/api/auth/logout`
- `/api/health`
- `/v1/models`
- `/models`
- `/v1/chat/completions`
- React 页面和静态资源

OpenAI-compatible 接口继续使用现有网关 API Key，不叠加控制台 Cookie 认证。健康检查保持公开，Docker Compose 不需要修改。

## 3. 后端会话

Go 服务启动时通过加密安全随机数生成一个 HMAC 会话密钥。服务不把密码或会话写入 Cookie。

登录成功后生成包含过期时间的签名令牌，并通过 Cookie 返回：

- Cookie 名称：`st_preset_session`
- `HttpOnly=true`
- `SameSite=Lax`
- `Path=/`
- 有效期 7 天
- HTTPS 请求使用 `Secure=true`
- 直接 HTTP 请求使用 `Secure=false`

服务重启会生成新的签名密钥，因此已有 Cookie 自动失效。该行为是当前固定单账号内部服务的明确约束。

后端使用常量时间比较验证账号、密码和签名。登录请求正文限制在较小范围内，非法 JSON、错误凭据和过期会话都返回明确的 JSON 错误。

## 4. 认证接口

### 4.1 登录

`POST /api/auth/login`

请求：

```json
{
  "username": "wscz",
  "password": "wscz123."
}
```

成功时设置 Cookie，并返回账号和过期时间。凭据错误时返回 HTTP 401，不设置 Cookie。

### 4.2 查询会话

`GET /api/auth/session`

有效会话返回：

```json
{
  "authenticated": true,
  "username": "wscz",
  "expires_at": "RFC3339 时间"
}
```

没有有效会话时返回 HTTP 401。

### 4.3 退出

`POST /api/auth/logout`

服务返回一个立即过期的同名 Cookie。接口无论当前会话是否有效都可以调用，以保证客户端能够清理本地状态。

## 5. 管理接口中间件

所有 `/api/admin/*` handler 注册时统一包装控制台认证中间件。认证失败时返回 HTTP 401 和统一错误代码 `console_auth_required`，不进入具体管理 handler。

该中间件不根据前端状态放行请求。直接调用管理接口也必须携带有效 Cookie。

## 6. React 登录流程

React 应用启动时先调用 `/api/auth/session`：

1. 检查期间显示简洁的加载状态，避免短暂展示管理页面。
2. 会话有效时加载现有控制台及预设数据。
3. 会话无效时只显示登录页。
4. 登录成功后再加载预设列表。
5. 任意管理 API 返回 HTTP 401 时，统一清除前端登录状态并返回登录页。
6. 左侧导航栏提供退出按钮。退出成功或失败后，前端都回到登录页。

登录页包含账号输入框、密码输入框、提交按钮和错误提示。提交期间禁用按钮，防止重复请求。账号输入框默认填入 `wscz`，密码不预填。

## 7. 样式

登录页沿用现有深色主题、品牌标记、圆角输入框和状态提示，不引入新的 UI 框架。桌面和移动端均保持表单居中且可完整操作。

## 8. 安全边界

仓库为公开仓库，固定凭据会公开可见。该登录只作为内部控制台的访问门槛，不作为互联网暴露场景的高强度身份认证。

生产部署仍建议通过 HTTPS 访问，避免 HTTP 网络中的凭据和 Cookie 被截获。

## 9. 验证范围

按照项目约束不增加或运行自动化测试，只执行：

- React 生产构建。
- Go 格式化和编译检查。

用户部署后手动验证登录、刷新保持、退出、会话过期、管理接口拦截以及 OpenAI-compatible 接口不受影响。
