# music_local

一个本地音乐库服务：

- **后端**：Go（HTTP API + 可选托管 `web/dist` 静态站点）
- **前端**：React + TypeScript + Vite（构建产物输出到 `web/dist`）
- **部署方式**：本地运行 / Docker 镜像 / Docker Compose（前后端分离，Nginx 同域反代到后端）

## 快速开始（本地运行）

### 1) 启动后端（Go）

在项目根目录执行：

```powershell
go run ./cmd/server/main.go
```

默认行为：

- **监听地址**：`:8787`
- **数据目录**：`./data`
- **数据库**：`./music.db`
- **前端静态目录**：`./web/dist`（若存在则可由后端托管）
- **CORS**：默认允许 `http://localhost:5173`（配合前端 dev server）

### 2) 启动前端开发服务器（Vite）

在另一个终端：

```powershell
cd .\web
npm install
npm run dev
```

前端 dev server 默认 `http://localhost:5173`，并通过代理把 `/api`、`/health` 转发到后端 `http://127.0.0.1:8787`（见 `web/vite.config.ts`）。

## 配置（环境变量）

后端通过环境变量配置（见 `internal/config/config.go`）：

- **`MUSIC_ADDR`**：监听地址，默认 `:8787`
- **`MUSIC_DATA_DIR`**：音乐文件扫描根目录，默认 `./data`
- **`MUSIC_DB_PATH`**：SQLite DB 路径，默认 `./music.db`
- **`MUSIC_WEB_DIST`**：前端静态文件目录，默认 `./web/dist`
- **`MUSIC_JWT_SECRET`**：JWT 密钥
  - 未设置时会使用固定的开发默认值并打印 warning
  - **生产环境务必设置为强随机值**
- **`MUSIC_CORS_ORIGIN`**：CORS 允许的 origin，默认 `http://localhost:5173`

PowerShell 示例：

```powershell
$env:MUSIC_ADDR=":8788"
$env:MUSIC_DATA_DIR="D:\Music"
$env:MUSIC_DB_PATH="D:\music_local\music.db"
$env:MUSIC_JWT_SECRET="please-change-me"
go run ./cmd/server/main.go
```

## 常见问题

### 端口被占用（`bind: Only one usage...`）

这是 Windows 下端口占用导致的。可用以下方式结束占用进程：

```powershell
netstat -ano | Select-String ":8787"
taskkill /PID <PID> /F
```

或直接换端口启动：

```powershell
$env:MUSIC_ADDR=":8788"
go run ./cmd/server/main.go
```

## 构建前端（产出 `web/dist`）

```powershell
cd .\web
npm ci
npm run build
```

构建完成后，静态资源在 `web/dist`。若你希望后端直接托管静态站点，确保 `MUSIC_WEB_DIST` 指向该目录（默认就是）。

## Docker

### 构建后端镜像

在项目根目录：

```powershell
docker build -f Dockerfile.server -t music_local_server:latest .
```

### 构建前端镜像（Nginx 托管 + 反代 `/api` 到后端）

```powershell
docker build -f web/Dockerfile.web -t music_local_web:latest ./web
```

> `music_local_web` 镜像内置 `web/nginx.conf`：将 `/api/`、`/health` 反代到 Compose 服务名 `music_local_server:8787`。

### Docker Compose 一键启动（推荐）

```powershell
docker compose up -d --build
```

默认端口：

- **API**：`http://localhost:8787`
- **Web**：`http://localhost:8080`

默认持久化：

- `./data` → 容器 `/data`（音乐库目录）
- `./_db` → 容器 `/db`（SQLite 存放目录，文件为 `/db/music.db`）

停止：

```powershell
docker compose down
```

## 文档

- 构建命令速查：`build.md`

