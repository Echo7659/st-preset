# Docker 源码部署设计

## 1. 目标

为 TG/v4 预设中间件提供可以在服务器直接从源码构建和运行的 Docker Compose 配置。部署不依赖服务器预装 Go 或 Node.js，并持久化 SQLite 数据库和管理配置。

## 2. 构建方案

Dockerfile 使用三个阶段：

1. Node.js 构建阶段安装 `web/package-lock.json` 锁定的依赖并生成 React 静态资源。
2. Go 构建阶段编译嵌入最新前端资源的 Linux 静态可执行文件。
3. Alpine 运行阶段只保留可执行文件、CA 证书和健康检查所需工具。

镜像在部署服务器上按服务器自身架构构建，不固定为 amd64 或 arm64。

## 3. Compose 配置

根目录 `docker-compose.yml` 定义一个 `st-preset` 服务：

- 使用根目录作为构建上下文和根目录 Dockerfile。
- 容器名称为 `st-preset`。
- 宿主机端口 `8008` 映射到容器端口 `8080`。
- `ST_PRESET_LISTEN` 设置为 `0.0.0.0:8080`。
- `ST_PRESET_DATA` 设置为 `/app/data`。
- 宿主机 `./data` 挂载到容器 `/app/data`。
- 重启策略为 `unless-stopped`。
- 健康检查请求容器内部的 `http://127.0.0.1:8080/api/health`。

部署后的管理页面和 OpenAI-compatible Base URL 分别为：

- `http://服务器地址:8008/`
- `http://服务器地址:8008/v1`

## 4. 数据持久化

SQLite 数据库、网关 API Key、上游配置、预设、变量和 Debug 记录都保存在宿主机 `./data`。重新构建、删除或替换容器不会删除该目录。

Compose 不注入上游密钥或对外 API Key。相关值继续由管理页面写入 SQLite。

## 5. 构建上下文

根目录 `.dockerignore` 排除以下内容：

- Git 元数据。
- 本地运行数据和日志。
- `SillyTavern/` 源码副本。
- 本地 Node.js 依赖和已有的前端构建产物。
- 编辑器和操作系统临时文件。

`TG.json` 和 `v4.json` 保留在源码目录，但不复制到最终运行镜像。预设仍通过管理页面导入。

## 6. 运行和升级

首次部署或源码升级后执行：

```bash
docker compose up -d --build
```

查看状态和日志：

```bash
docker compose ps
docker compose logs -f st-preset
```

停止服务但保留数据：

```bash
docker compose down
```

不在部署说明中使用 `docker compose down -v`，避免用户误删持久化数据。

## 7. 验证范围

实现后只执行以下静态和构建检查，不启动容器进行功能测试：

- Docker Compose 配置解析。
- React 生产构建。
- Go 生产构建。

服务启动和接口调用由用户在服务器上手动验证。
