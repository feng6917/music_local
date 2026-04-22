# 构建与运行速查

本文档是命令速查；更完整的说明见 `README.md`。

## 本地运行

### 后端（Go）

在项目根目录：

```powershell
go run ./cmd/server/main.go
```

自定义端口示例：

```powershell
$env:MUSIC_ADDR=":8788"
go run ./cmd/server/main.go
```

### 前端（Vite）

```powershell
cd .\web
npm install
npm run dev
```

## 构建前端产物（输出到 `web/dist`）

```powershell
cd .\web
npm ci
npm run build
```

## Docker 镜像

### 构建后端镜像

在项目根目录：

```powershell
docker build -f Dockerfile.server -t music_local_server:latest .
```

### 构建前端镜像（Nginx + 反代 API）

在项目根目录：

```powershell
docker build -f web/Dockerfile.web -t music_local_web:latest ./web
```

## Docker Compose

启动（后台）：

```powershell
docker compose up -d --build
```

停止：

```powershell
docker compose down
```