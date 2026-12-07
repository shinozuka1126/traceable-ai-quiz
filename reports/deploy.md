# 部署自动化证据

- 手段：脚本 `scripts/deploy.mjs`（`make deploy` 等价）
- 命令：`node scripts/deploy.mjs`
- 原始输出：`reports/deploy.log`

## 查了什么

1. 从 Docker 未启动的状态开始，一条命令能否完成部署。
2. 部署后服务是否真正可用，而不是只启动容器。

## 判据

- 退出码 0；
- `/api/readyz` 返回 200；
- 首页返回 200；
- 全部服务 healthy（`migrate` 为一次性执行后退出）。

## 结果

2026-12-07 在本机 Docker 关闭后执行：

```text
[deploy 1/6] 检查 .env
[deploy 2/6] 检查 Docker
[deploy 3/6] 校验 Compose 配置
[deploy 4/6] 构建 api / worker / web 镜像
[deploy 5/6] 启动服务（含迁移）并等待 healthy
[deploy 6/6] 健康检查 http://127.0.0.1:18080/api/readyz
NAME                         STATUS
traceable-ai-quiz-api-1      Up 12 seconds (healthy)
traceable-ai-quiz-mysql-1    Up 32 seconds (healthy)
traceable-ai-quiz-qdrant-1   Up 32 seconds (healthy)
traceable-ai-quiz-web-1      Up 5 seconds (healthy)
traceable-ai-quiz-worker-1   Up 11 seconds
{"status":"deployed","readyz":200,"web":200,"url":"http://127.0.0.1:18080","duration_ms":21371}
```

退出码 0，耗时 21.4 秒（镜像层已缓存）。

失败路径也验证过：Docker 未启动时脚本在 `[deploy 2/6]` 直接以退出码 1 结束，并提示「Docker 守护进程不可达，请先启动 Docker Desktop」，不会继续构建或启动。

## 持续交付

`.github/workflows/release.yml`：合并到 `main` 或手动触发时，按 `api`、`worker`、`web` 三个 target 自动构建镜像并推送到 GHCR：

- `ghcr.io/xugaopeng0/traceable-ai-quiz-<target>:<commit-sha>`
- `ghcr.io/xugaopeng0/traceable-ai-quiz-<target>:latest`

镜像参数取自 `.env.example` 的锁定镜像；构建缓存用 GitHub Actions cache。该工作流在首次合并后运行，运行记录见仓库 Actions 页。

## 说明

- 「自动部署」指本机一条命令完成构建、迁移、启动与健康门禁，以及合并后自动发布镜像；不是「自动上线到某台服务器」——那需要目标主机与 SSH 凭据，本项目没有这样的环境。
- 脚本只读 `.env`，不打印密钥。
