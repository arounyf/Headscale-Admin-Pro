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
- 2026-11-28：Headscale-Admin-Pro 前后端分离版本发布（Vue 3 前端 + headscale 内置面板后端）

# 部署

```shell
mkdir ~/hs-admin
cd ~/hs-admin
wget https://github.com/arounyf/Headscale-Admin-Pro/raw/main/docker-compose.yml
docker-compose up -d
```

1. 访问 `http://ip:8080`，在「注册账号」页创建用户名为 **admin** 的账号。该账号
   自动成为管理员，其余注册用户默认为普通用户。

2. 在「设置」中配置 server url、网卡等参数。输入框失焦后自动保存

   面板自身的设置（注册开关、默认节点数、SMTP 等）保存在
   `~/hs-admin/data/panel_settings.yaml`，由设置页维护，不写在 `config.yaml` 里。

   server url 为客户端访问 Headscale 的地址，局域网可填 `http://192.168.1.10:8080`，
   配置反向代理后可填 `https://hs.example.com`


3. DERP 默认只使用官方中继（`derp.urls`），开箱可用，不需要额外配置，容器没有
   HTTPS 也能正常启动。

   面板的 DERP 流量统计只覆盖内置 DERP。需要自建中继或查看流量时，在
   `~/hs-admin/config/config.yaml` 的 `derp.server` 里把 `enabled` 改成 `true`，
   并确保 `server_url` 是客户端可访问的 HTTPS 地址、放行 `3478/udp`；否则保持
   默认的官方 DERP 即可。

4. 建议在前面套一层 Nginx 做 HTTPS，示例见 `nginx-example.conf`。面板检测到
   HTTPS（直连 TLS，或 Nginx 传入 `X-Forwarded-Proto: https`）会给会话 Cookie
   加 `Secure`；反向代理没传这个头时，请确保 `server_url` 是 https 地址。
   面板的写接口会校验请求 Origin，会话 Cookie 使用 `SameSite=Strict`。

   套了反代后，把反代地址写进 `config.yaml` 的 `trusted_proxies`（例如
   `127.0.0.1/32`），否则面板和审计日志记录到的都是反代 IP，不是客户端真实地址。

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

> `hs` 表示 Headscale 的非官方定制版本，两者可互相迁移但是需要修改一下数据库
> 从v5.8版本开始，面板升级会自动备份数据

| Headscale-Admin-Pro | 内置的 Headscale |
| --- | --- |
| v3.x | v0.27.x-hs |
| v4.x | v0.28.x-hs |
| v5.x | v0.29.x-hs |


# 升级

删除旧容器和镜像。重新启动即可，初始化与迁移备份由 Headscale 自动完成。

```bash
cd ~/hs-admin

# 自动检查并拉取 latest，镜像有更新就用新镜像重建容器
docker compose up -d --pull always --force-recreate
```

`--pull always` 让 compose 每次都向镜像仓库确认 latest 的 digest，本地是旧的
就自动下载；`--force-recreate` 保证用新镜像重建容器（数据都在挂载目录里，不受影响）。

如果执行后版本没变，说明镜像源的 latest 缓存了旧 digest。这时再手动删掉本地
镜像重拉一次即可：

```bash
docker compose down
docker image rm runyf/hs-admin:latest
docker compose pull
docker compose up -d
```

启动时的行为：

- 首次部署且 `/etc/headscale/config.yaml` 不存在：复制镜像内的 config、derp、
  acl.hujson 配置，并生成默认的 `data/panel_settings.yaml`；
- 升级（数据库版本或构建信息与上次启动不一致）：先把 `config/` 和 `data/`
  （不含 `backup/`）快照到项目目录下的 `backup/<时间>/`，再执行数据库迁移；
- 版本一致：直接启动。

是否升级看两处：数据库里记录的 headscale 版本，以及 `data/panel-build.json`
里上次启动的构建信息。换过镜像就会触发备份。

从 v5.7 升级时面板设置不迁移，会使用默认值，需要在「设置」页重新配置注册开关、
SMTP 等。`config.yaml` 里的 `open_user_reg`、`smtp_*`、`ip_api_source` 等旧键
不再读取，可以删掉。

升级后可检查日志：

```bash
docker logs hs-admin | grep -E 'backed up before migration|starting headscale'
```

Headscale 仅允许单次升级一个 minor（如 `v0.29.7` → `v0.29.8`）。跨多个 minor 会
被拒绝启动，需按提示逐级升级。

升级备份保存在项目目录下的 `backup/<时间>/`（和 `config/`、`data/` 并排），
不会自动清理，目录结构为：

```text
backup/20261129002104/
├── config/     # 升级前的 /etc/headscale
└── data/       # 升级前的 /var/lib/headscale（不含 headscale.log）
    └── db.sqlite
```

日志不参与备份：它没有回滚价值，生产上又可能长到 GB 级。

compose 里的 `./backup:/var/lib/backup` 挂载必须保留；没有这个挂载时会退回
写到 `data/backup/`（并在日志里警告），因为容器可写层里的备份会随容器重建丢失。

回滚步骤：将 compose 中的镜像改回旧版本，恢复数据库（需要的话连同配置）后启动。

```bash
cd ~/hs-admin
docker compose down

cp backup/<时间>/data/db.sqlite data/db.sqlite
rm -f data/db.sqlite-wal data/db.sqlite-shm

# 可选：连配置一起回滚
cp -a backup/<时间>/config/. config/

docker compose up -d
```

从旧的单目录部署升级时，记得在 compose 里补上 `./backup:/var/lib/backup`。

旧版本的 `/app` 目录已不再使用，compose 中的 `./app:/app` 挂载可以移除。

# 系统截图

点击缩略图查看原图。

<table>
  <tr>
    <td align="center"><a href="docs/screenshots/console.png"><img src="docs/screenshots/console.png" width="270" alt="控制台"></a><br><sub>控制台</sub></td>
    <td align="center"><a href="docs/screenshots/user.png"><img src="docs/screenshots/user.png" width="270" alt="用户管理"></a><br><sub>用户管理</sub></td>
    <td align="center"><a href="docs/screenshots/user-analysis.png"><img src="docs/screenshots/user-analysis.png" width="270" alt="用户分析"></a><br><sub>用户分析</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/screenshots/node.png"><img src="docs/screenshots/node.png" width="270" alt="节点管理"></a><br><sub>节点管理</sub></td>
    <td align="center"><a href="docs/screenshots/route.png"><img src="docs/screenshots/route.png" width="270" alt="路由管理"></a><br><sub>路由管理</sub></td>
    <td align="center"><a href="docs/screenshots/acl.png"><img src="docs/screenshots/acl.png" width="270" alt="ACL 策略"></a><br><sub>ACL 策略</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/screenshots/preauthkey.png"><img src="docs/screenshots/preauthkey.png" width="270" alt="预认证密钥"></a><br><sub>预认证密钥</sub></td>
    <td align="center"><a href="docs/screenshots/deploy.png"><img src="docs/screenshots/deploy.png" width="270" alt="指令"></a><br><sub>指令</sub></td>
    <td align="center"><a href="docs/screenshots/log.png"><img src="docs/screenshots/log.png" width="270" alt="日志"></a><br><sub>日志</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/screenshots/settings.png"><img src="docs/screenshots/settings.png" width="270" alt="设置"></a><br><sub>设置</sub></td>
    <td align="center"><a href="docs/screenshots/dark-en.png"><img src="docs/screenshots/dark-en.png" width="270" alt="English / 夜间模式"></a><br><sub>English / 夜间模式</sub></td>
    <td align="center"><a href="docs/screenshots/login.png"><img src="docs/screenshots/login.png" width="270" alt="登录页"></a><br><sub>登录页</sub></td>
  </tr>
  <tr>
    <td align="center"><a href="docs/screenshots/register.png"><img src="docs/screenshots/register.png" width="270" alt="注册页"></a><br><sub>注册页</sub></td>
    <td></td>
    <td></td>
  </tr>
</table>
