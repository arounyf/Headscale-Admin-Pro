# 介绍
[![GitHub repo size](https://img.shields.io/github/repo-size/arounyf/Headscale-Admin-Pro)](https://github.com/arounyf/headscale-Admin)
[![Docker Image Size](https://img.shields.io/docker/image-size/runyf/hs-admin)](https://hub.docker.com/r/runyf/hs-admin)
[![docker pulls](https://img.shields.io/docker/pulls/runyf/hs-admin.svg?color=brightgreen)](https://hub.docker.com/r/runyf/hs-admin)
[![platform](https://img.shields.io/badge/platform-linux%2Famd64-brightgreen)](https://hub.docker.com/r/runyf/hs-admin/tags)

Headscale-Admin-Pro 是 Headscale 的 Web 管理面板，提供用户、节点、路由、ACL、
预授权密钥和操作日志管理。镜像内置 Headscale，单容器部署。

v5.8（2026-11-28）完成前后端分离：前端使用 Vue 3 + Element Plus，面板后端并入
Headscale 进程，容器仅运行 `headscale serve`，8080 端口同时提供控制面和管理接口。
此版本新增实时 DERP 流量、用户分析、中英文切换和夜间模式，并加强了登录验证码与
操作日志。

官方 QQ 群：892467054

# 时间线
- 2024-06：开始接触 Headscale
- 2024-09-08：headscale-Admin 首次发布
- 2025-03-26：Headscale-Admin-Pro（Python 重构版）发布
- 2026-11-28：Headscale-Admin-Pro 前后端分离版本发布

# 部署

```shell
mkdir ~/hs-admin
cd ~/hs-admin
wget https://raw.githubusercontent.com/arounyf/Headscale-Admin-Pro/refs/heads/main/docker-compose.yml
docker-compose up -d
```

1. 访问 `http://ip:8080`，在「注册账号」页创建用户名为 **admin** 的账号。该账号
   自动成为管理员，其余注册用户为普通用户。

   前端资源位于容器的 `/var/lib/headscale/web`（宿主机 `~/hs-admin/data/web`），
   升级清空 `/app` 不影响。该目录为空时需将发布包的 `web/` 放入，否则 8080 只提供
   接口，没有管理页面。

2. 在「设置」中配置 server url、网卡等参数。输入框失焦后自动保存，DNS 修改后需
   重启 Headscale 生效。

   server url 为客户端访问 Headscale 的地址，局域网可填 `http://192.168.1.10:8080`，
   配置反向代理后可填 `https://hs.example.com`。默认值 `http://<你的域名>:8080`
   是占位符，未修改时「指令」页生成的 `tailscale up --login-server=...` 命令会因
   域名无法解析而失败。

   该项对应配置文件 `~/hs-admin/config/config.yaml` 中的 `server_url`，在设置页保存
   时同步写入。

3. 配置 DERP 中转服务器，配置文件为 `~/hs-admin/config/config.yaml`。

4. 建议在前面套一层 Nginx 做 HTTPS，示例见 `nginx-example.conf`。面板检测到
   HTTPS（直连 TLS，或 Nginx 传入 `X-Forwarded-Proto: https`）会给会话 Cookie
   加 `Secure`；反向代理没传这个头时，请确保 `server_url` 是 https 地址。
   面板的写接口会校验请求 Origin，会话 Cookie 使用 `SameSite=Strict`。

# 项目结构

- `headscale/hscontrol/webui*.go`：面板后端，运行于 Headscale 进程内。
- `frontend/`：Vue 3 + Element Plus 前端源码，Dockerfile 构建时打包到镜像的
  `/web-dist`；若 `/var/lib/headscale/web` 存在 `index.html`，则优先使用后者。
- `archive/`：旧版 Flask 后端与 Layui 前端，仅作参考，不参与构建和镜像。

前端本地开发：

```bash
cd frontend
npm install
npm run dev     # 代理目标通过 VITE_PROXY_TARGET 指定
npm run build   # 产物位于 frontend/dist
```

# 功能

- 用户管理：到期时间、节点数限制、路由权限、启用状态
- 节点管理：重命名、标签、节点注册
- 路由审批与启停
- ACL 在线编辑（HuJSON，带语法检查）
- 预授权密钥管理
- 结构化操作审计：操作、对象、结果、来源 IP
- 实时 DERP 流量与用户分析
- 中英文切换、夜间模式
- 内置 Headscale、在线配置、节点接入命令生成

# 版本关系

> `hs` 表示 Headscale 的非官方修改版，修改主要与数据库适配相关。v3.0 起支持跨一个
> 版本升级，升级前请备份数据。

| Headscale-Admin-Pro | 内置的 Headscale |
| --- | --- |
| v3.x | v0.27.x-hs |
| v4.x | v0.28.x-hs |
| v5.x | v0.29.x-hs |

从 v5.4.1 起，Headscale 源码以 `git subtree` 形式放在 [`headscale/`](headscale/)，
镜像中的二进制直接由该目录构建，版本与面板保持一致。版本号取
`headscale/CHANGELOG.md` 顶部上游最新发布的 `x.y.z` 并追加 `-hs`，可在控制台
「服务状态」中查看。上游同步方式及修改注意事项见
[`headscale/MERGING-UPSTREAM.md`](headscale/MERGING-UPSTREAM.md)。

# 升级

更换镜像并重启容器。初始化与迁移备份由 Headscale 完成，容器内无启动脚本。

```bash
cd ~/hs-admin

# 修改 compose 中的镜像版本
sed -i 's|^\s*image:\s*.*|    image: runyf/hs-admin:v5.8|' docker-compose.yml

docker compose pull
docker compose up -d
```

启动时的行为：

- 首次部署且 `/etc/headscale/config.yaml` 不存在：复制镜像内的 config、derp、
  acl.hujson 配置；
- 升级且数据库版本与二进制版本不一致：备份数据库至
  `data/backups/<时间>/db.sqlite` 后执行迁移；
- 版本一致：直接启动。

升级后可检查日志：

```bash
docker logs hs-admin | grep -E 'backed up before migration|starting headscale'
```

Headscale 仅允许单次升级一个 minor（如 `v0.29.7` → `v0.29.8`）。跨多个 minor 会
被拒绝启动，需按提示逐级升级。

迁移备份保存在 `data/backups/<时间>/`，不会自动清理。回滚步骤：将 compose 中的
镜像改回旧版本，恢复对应数据库后启动。

```bash
cd ~/hs-admin
docker compose down
cp data/backups/<时间>/db.sqlite data/db.sqlite
rm -f data/db.sqlite-wal data/db.sqlite-shm
docker compose up -d
```

旧版本的 `/app` 目录已不再使用，compose 中的 `./app:/app` 挂载可以移除。

# 系统截图

演示数据均为虚构。

<img width="1280" alt="控制台" src="docs/screenshots/console.png" />
<img width="1280" alt="用户管理" src="docs/screenshots/user.png" />
<img width="1280" alt="用户分析" src="docs/screenshots/user-analysis.png" />
<img width="1280" alt="节点管理" src="docs/screenshots/node.png" />
<img width="1280" alt="路由管理" src="docs/screenshots/route.png" />
<img width="1280" alt="ACL 策略" src="docs/screenshots/acl.png" />
<img width="1280" alt="预认证密钥" src="docs/screenshots/preauthkey.png" />
<img width="1280" alt="指令" src="docs/screenshots/deploy.png" />
<img width="1280" alt="日志" src="docs/screenshots/log.png" />
<img width="1280" alt="设置" src="docs/screenshots/settings.png" />
<img width="1280" alt="English / 夜间模式" src="docs/screenshots/dark-en.png" />
<img width="1280" alt="登录页" src="docs/screenshots/login.png" />
<img width="1280" alt="注册页" src="docs/screenshots/register.png" />
