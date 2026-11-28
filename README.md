# 介绍
[![GitHub repo size](https://img.shields.io/github/repo-size/arounyf/Headscale-Admin-Pro)](https://github.com/arounyf/headscale-Admin)
[![Docker Image Size](https://img.shields.io/docker/image-size/runyf/hs-admin)](https://hub.docker.com/r/runyf/hs-admin)
[![docker pulls](https://img.shields.io/docker/pulls/runyf/hs-admin.svg?color=brightgreen)](https://hub.docker.com/r/runyf/hs-admin)
[![platform](https://img.shields.io/badge/platform-linux%2Famd64-brightgreen)](https://hub.docker.com/r/runyf/hs-admin/tags)

Headscale-Admin-Pro 是给 headscale 用的网页管理面板。用户、节点、路由、ACL、
预授权密钥和日志都能在页面上处理，镜像里直接带 headscale，一个容器就能跑起来。

2026-11-28 发布了 v5.8。这个版本把前后端分开了：前端换成 Vue 3 + Element Plus，
面板后端并进 headscale 进程，容器里现在只有 `headscale serve` 一个进程，8080
既是控制面也是管理后台。界面重新做了一版，加了实时 DERP 流量、用户分析、中英文
切换和夜间模式；登录验证码也加了点干扰，没那么好认了。

官方 QQ 群：892467054

# 时间线
2024 年 6 月开始接触 headscale   
2024 年 9 月 8 日 headscale-Admin 首个版本发布   
2025 年 3 月 26 日 Headscale-Admin-Pro 基于 Python 重构的版本发布   
2026 年 11 月 28 日 Headscale-Admin-Pro 前后端分离版本发布（Vue 3 前端 + headscale 内置面板后端）


# 部署

```shell
mkdir ~/hs-admin
cd ~/hs-admin
wget https://raw.githubusercontent.com/arounyf/Headscale-Admin-Pro/refs/heads/main/docker-compose.yml
docker-compose up -d
```

1. 浏览器打开 `http://ip:8080`，第一次先在「注册账号」注册一个用户名为 **admin**
   的账号，这个账号就是管理员，后面注册的都是普通用户。

   前端文件放在容器的 `/var/lib/headscale/web`，宿主机上是 `~/hs-admin/data/web`。
   升级时清空 `/app` 不会动这里。如果这个目录是空的，把发布包里的 `web/` 放进去，
   不然 8080 只有接口、没有页面。

2. 进「设置」改 server url、网卡这些，改完不用点保存，失焦就自动存了；DNS 改完
   要点右边的「重启 headscale」才生效。

   server url 填客户端能访问到的地址，比如局域网用 `http://192.168.1.10:8080`，
   配了反向代理就用 `https://hs.example.com`。出厂值 `http://<你的域名>:8080`
   只是占位，不改的话「指令」页里那条 `tailscale up --login-server=...` 在客户端
   会解析失败，报的是域名找不到，不太容易联想到是这个设置。

   这个值就是配置文件 `~/hs-admin/config/config.yaml` 里的 `server_url`，在设置页
   保存的时候会一起写进去。

3. 配置 DERP 中转，文件在 `~/hs-admin/config/config.yaml`。

4. 需要的话再配 nginx，示例见 `nginx-example.conf`。


# 项目结构

后端在 `headscale/hscontrol/webui*.go`，跑在 headscale 进程里；8080 端口
同时处理 Tailscale 控制面和面板请求，没有单独的 Python 进程了。

前端源码在 [`frontend/`](frontend/)，Vue 3 + Element Plus，Dockerfile 构建时
打包进镜像的 `/web-dist`。如果 `/var/lib/headscale/web` 里有 `index.html`，
会优先用那一份，方便不重建镜像直接替换前端。

旧的 Flask 代码放在 `archive/flask-backend/`，旧的 Layui 前端在
`archive/layui-frontend/`，只留作参考，不参与构建，也不进镜像。

前端本地开发：

```bash
cd frontend
npm install
npm run dev     # 代理到 https://<服务器>:8080，用 VITE_PROXY_TARGET 改目标
npm run build   # 产物在 frontend/dist
```

# 功能

- 用户管理：到期时间、节点数限制、路由权限、启用/停用
- 节点管理：改名、打标签、注册节点
- 路由审批，开关直接点
- ACL 在线编辑，HuJSON 格式，带语法检查
- 预授权密钥管理
- 面板操作日志
- 实时 DERP 流量、用户分析（节点 / 流量 / 登录次数）
- 中英文切换和夜间模式
- 内置 headscale、在线修改配置、一键生成添加节点命令


# 版本关系

> hs 表示这不是官方原版 headscale。因为数据库适配，代码做过修改。从 v3.0 开始
> 支持从上一个版本升级，升级前一定先备份数据。

| Headscale-Admin-Pro | 内置的 headscale |
| --- | --- |
| v3.x | v0.27.x-hs |
| v4.x | v0.28.x-hs |
| v5.x | v0.29.x-hs |

从 v5.4.1 起，headscale 源码用 `git subtree` 放在 [`headscale/`](headscale/)，
镜像里的二进制直接从这棵树编，不会出现面板和 headscale 版本对不上的情况。
版本号取 `headscale/CHANGELOG.md` 顶部上游最新发布的 `x.y.z`，后面加 `-hs`，
控制台「服务状态」里能看到，比如 `v0.29.8-hs`。上游怎么同步、改 headscale
代码要注意什么，写在 [`headscale/MERGING-UPSTREAM.md`](headscale/MERGING-UPSTREAM.md)。


# 升级

换镜像重启就行。容器里没有启动脚本，初始化和迁移备份都由 headscale 自己完成。

```bash
cd ~/hs-admin

# 改 compose 里的版本
sed -i 's|^\s*image:\s*.*|    image: runyf/hs-admin:v5.8|' docker-compose.yml

docker compose pull
docker compose up -d
```

启动的时候大概是这样：

- 第一次部署，`/etc/headscale` 里没有 `config.yaml`，会把镜像里带的
  config / derp / acl.hujson 复制过去；
- 升级时数据库里的版本和二进制版本不一样，先把数据库备份到
  `data/backups/<时间>/db.sqlite`，再做迁移；
- 版本一样就什么都不做，直接启动。

跑完可以看一眼日志：

```bash
docker logs hs-admin | grep -E 'backed up before migration|starting headscale'
```

headscale 一次只允许升一个 minor，比如 `v0.29.7` 到 `v0.29.8`。跨多个 minor
会被拒绝启动，并提示先升到中间版本，按提示一级一级升就行。

迁移前的备份都在 `data/backups/<时间>/`，不会自动删。要回滚的话，把 compose
里的镜像改回旧 tag，恢复对应的数据库，再启动：

```bash
cd ~/hs-admin
docker compose down
cp data/backups/<时间>/db.sqlite data/db.sqlite
rm -f data/db.sqlite-wal data/db.sqlite-shm
docker compose up -d
```

旧版本的 `/app` 目录已经不用了，面板后端并进 headscale 了，compose 里的
`./app:/app` 可以删掉。


# 系统截图

截图里的用户名、路由和数据都是虚构的。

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
