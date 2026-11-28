
# 介绍
[![GitHub repo size](https://img.shields.io/github/repo-size/arounyf/Headscale-Admin-Pro)](https://github.com/arounyf/headscale-Admin)
[![Docker Image Size](https://img.shields.io/docker/image-size/runyf/hs-admin)](https://hub.docker.com/r/runyf/hs-admin)
[![docker pulls](https://img.shields.io/docker/pulls/runyf/hs-admin.svg?color=brightgreen)](https://hub.docker.com/r/runyf/hs-admin)
[![platform](https://img.shields.io/badge/platform-linux%2Famd64-brightgreen)](https://hub.docker.com/r/runyf/hs-admin/tags)

## v5.8：前后端分离架构（2026-11-28）

1、**前后端分离**：前端是 Vue 3 + Element Plus 单页应用（源码在 [`frontend/`](frontend/)），
   面板 API 整体并入 headscale 进程，容器里只跑 `headscale serve` 一个进程
2、**全新控制台**：实时 DERP 流量曲线、用户情况汇总、用户分析（节点 / 流量 / 登录次数）
3、**中英文切换 + 夜间模式**：偏好保存在浏览器本地，登录页也可以切换
4、**安全加固**：登录验证码增加形变、噪点和位移滤镜；面板操作日志覆盖各场景
5、容器内置 headscale、流量监测和在线配置，无需额外安装插件

官方qq群： 892467054
# 时间线
2024年6月开始接触 headscale   
2024年9月8日 headscale-Admin 首个版本正式发布   
2025年3月26日 Headscale-Admin-Pro 基于python重构新版本正式发布   
2026年11月28日 Headscale-Admin-Pro 前后端分离架构版本正式发布（Vue 3 前端 + headscale 内置面板后端） 


# 使用docker部署
```shell
mkdir ~/hs-admin
cd ~/hs-admin
wget https://raw.githubusercontent.com/arounyf/Headscale-Admin-Pro/refs/heads/main/docker-compose.yml
docker-compose up -d
```

   
1、访问 `http://ip:8080`，首次在「注册账号」页注册用户名为 **admin** 的账号，
   即成为系统管理员（其余注册用户都是普通用户）

   前端页面在容器的 `/var/lib/headscale/web`（宿主机 `~/hs-admin/data/web`）。
   升级时清空 `/app` 不会丢；首次部署如果该目录为空，需要把发布包里的 `web/`
   放进去，否则 8080 只有接口没有界面。

2、进入后台「设置」，修改 **server url**、网卡名等，修改之后点击保存；
   改 DNS 后点「重启 headscale」生效

   server url 是**客户端连接 headscale 的地址**，要填客户端访问得到的地址，例如
   `http://192.168.1.10:8080`（局域网直连）或 `https://hs.example.com`（配好反向代理后）。
   出厂值 `http://<你的域名>:8080` 只是占位符：**不改的话，「指令」页给出的第一条命令
   `tailscale up --login-server=...` 会在客户端上解析失败**（报的是域名解析不了，
   不会指向这个设置项，容易卡在这一步）。

   它就是配置文件 `~/hs-admin/config/config.yaml` 里的 `server_url`，在设置页保存时会重写该文件。

3、配置derp中转服务器（headscale配置文件路径 ~/hs-admin/config/config.yaml）

4、配置nginx，配置示例 nginx-example.conf(可选)



# 架构说明

- **后端**：面板后端已经从 Flask 整体搬进 headscale 进程
  （`headscale/hscontrol/webui*.go`），容器里只跑 `headscale serve` 一个进程，
  8080 端口同时提供 Tailscale 控制面和管理后台。
- **前端**：Vue 3 + Element Plus 单页应用，源码在 [`frontend/`](frontend/)，
  构建阶段由 Dockerfile 生成并打进镜像（`/web-dist`）。如果
  `/var/lib/headscale/web` 里有 `index.html`，会优先用那一份（方便不重建镜像
  就替换前端）。
- **归档**：旧的 Flask 代码在 `archive/flask-backend/`，旧的 LayuiAdmin 前端在
  `archive/layui-frontend/`，都只作参考，不参与构建、不进镜像。

本地开发前端：

```bash
cd frontend
npm install
npm run dev     # 代理到 https://<服务器>:8080
npm run build   # 产物在 frontend/dist
```

# 功能
- 用户管理
- 用户独立后台
- 用户到期管理
- 流量统计
- 基于用户ACL
- 节点管理
- 路由管理
- 日志管理
- 预认证密钥管理
- 角色管理
- api和menu权限管理
- 内置headscale
- 内置配置在线修改
- 一键添加节点(需配置反向代理)
- 自动更新apikey


# 版本关系

> 注意 hs 代表非官方原版 headscale，因数据库适配问题不得不对 headscale 代码进行修改。从 v3.0 开始支持从上一个版本升级，操作之前请一定要备份好你的数据。

| Headscale-Admin-Pro | 内置的 headscale |
| --- | --- |
| v3.x | v0.27.x-hs |
| v4.x | v0.28.x-hs |
| v5.x | v0.29.x-hs |


v5.4.1 起 headscale 源码以 `git subtree` 并入本仓库的 [`headscale/`](headscale/) 目录，
二进制由 `Dockerfile` 从这棵树直接构建，两者永远出自同一个 commit。**版本号继承上游**：
构建时从 `headscale/CHANGELOG.md` 顶部取上游最新一次发布的 `x.y.z`，缀上 `-hs`
打进二进制，`git subtree pull` 之后自动就是对的，没有需要手工维护的数字，控制台
「服务状态」里那行显示的就是它（例如 `v0.29.8-hs`）。每个 Release 也会附上这个二进制
本身（`releases/download/<tag>/headscale`，linux/amd64），和镜像里跑的是同一个构建。
上游怎么同步、改 headscale 代码时要注意什么，见
[`headscale/MERGING-UPSTREAM.md`](headscale/MERGING-UPSTREAM.md)。

# 如何升级

换镜像、起容器即可。容器里没有任何启动脚本，初始化和迁移备份都由 headscale 自己完成。

## 标准操作

```bash
cd ~/hs-admin

# 1. 改 compose 里的目标版本
sed -i 's|^\s*image:\s*.*|    image: runyf/hs-admin:v5.8|' docker-compose.yml

# 2. 拉新镜像并启动
docker compose pull
docker compose up -d
```

启动时 headscale 会：

1. **首次部署**：`/etc/headscale` 里没有 `config.yaml` 时，把镜像自带的出厂配置
   （config / derp / acl.hujson）复制过去，开箱可用
2. **升级**：数据库里记录的版本和二进制版本不同，先备份一份数据库到
   `data/backups/<时间>/db.sqlite`，再执行迁移
3. 版本相同：不备份、不迁移，直接启动

升级完看日志确认：

```bash
docker logs hs-admin | grep -E 'backed up before migration|starting headscale'
```

## 跨版本限制

headscale 自己只允许一次升一个 minor（例如 `v0.29.7 → v0.29.8`）。跨多个 minor
会被直接拒绝启动并提示先升到中间版本 —— 这是上游的保护，按提示逐级升，不要绕过。

## 备份与回滚

- 迁移前的数据库备份在 `data/backups/<时间>/db.sqlite`，全部保留，不自动删除
- 回滚：把 compose 的 `image` 改回旧 tag，恢复对应备份，再启动：

```bash
cd ~/hs-admin
docker compose down
cp data/backups/<时间>/db.sqlite data/db.sqlite
# 同时删掉可能残留的 WAL 文件
rm -f data/db.sqlite-wal data/db.sqlite-shm
docker compose up -d
```

> 旧版本的 `/app` 目录已经不再使用（面板后端已并入 headscale），compose 里可以去掉
> `./app:/app` 这条挂载。


# 系统截图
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





