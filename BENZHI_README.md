# 评测说明

本项目是监听 8123 端口的长者配餐配送纯后端 API，使用 Go 编写并由 MySQL 持久化。

```bash
go build ./...
go test ./...
go run ./cmd/server
./build_benzhi_docker.sh elderly-meal-api-eval linux/arm64
./build_benzhi_docker.sh elderly-meal-api-eval linux/amd64
```

`benzhi.Dockerfile` 保留完整 Go 工具链并在镜像构建阶段下载依赖和执行编译。数据库通过 `DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME` 配置。
