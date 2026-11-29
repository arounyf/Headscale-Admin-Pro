# 上线流程

> **2026-11-29 起适用**：Flask 后端已退役，面板并入 headscale 进程，统一
> 8080；容器里没有 `init.sh`，也不挂载 `/app`。v5.7 → v5.8 的完整实操过程和
> 踩过的坑见 [`v5.8-upgrade-2026-11-29.md`](v5.8-upgrade-2026-11-29.md)。

原则不变：**把所有耗时动作挪到停机窗口之外。**

| 机器 | 角色 |
|---|---|
| 生产机 | 生产（公网，nginx 前置） |
| 测试机 | 容器 `hs-admin`，可随意折腾 |
| 测试节点 | tailscale 客户端 |

## 架构要点

- 单容器 `hs-admin`，`network_mode: host`，**8080 = 面板 + headscale**
- 挂载：`config -> /etc/headscale`、`data -> /var/lib/headscale`、
  `backup -> /var/lib/backup`
- nginx 终结 TLS，`/` 全部反代 8080（不再有 5000）

## 顺序

### 1. 升级前检查（服务照常跑）

```bash
cd ~/hs-admin
df -h /
docker ps --format '{{.Names}}\t{{.Image}}\t{{.Status}}'
du -sh data; ls -lh data
```

- 磁盘至少留出镜像大小 + 备份大小（日志不参与备份，见下）
- `data/headscale.log` 很大时先留尾部再 `truncate -s 0`，正在写的文件可以
  直接清空，进程会继续追加

### 2. 停机前（服务照常跑）

```bash
# 拉新镜像（最慢的一步，别放进停机窗口）
docker pull runyf/hs-admin:<tag>

# 手工快照，回滚用
TS=$(date +%Y%m%d%H%M%S)
cp -a config "config.pre-<版本>.$TS"
cp -a data   "data.pre-<版本>.$TS"
cp -a docker-compose.yaml "docker-compose.yaml.pre-<版本>.$TS"
cp -a /root/nginx/conf.d/hs-admin.conf "/root/nginx/conf.d/hs-admin.conf.pre-<版本>.$TS"
```

- 面板设置已从 `config.yaml` 拆到 `data/panel_settings.yaml`。**升级前手工
  预置**：`OPEN_USER_REG` / `DEFAULT_REG_DAYS` / `DEFAULT_NODE_COUNT` /
  `EMAIL_VERIFY_REG` / `SMTP_*`，值全部加双引号。没有文件时程序会写默认值，
  旧设置不会迁移。
- 新 compose 先写成 `.new`，新 nginx 配置也写成 `.new`，都不要在窗口里
  临时改。

### 3. 停机窗口（越短越好）

```bash
docker compose -f docker-compose.yaml down
mv docker-compose.yaml.new docker-compose.yaml
mkdir -p backup
docker compose -f docker-compose.yaml up -d
```

v5.8 没有 `/app`，**不需要清目录、不需要重新灌代码**。启动时若检测到升级
（数据库版本或构建信息变化，或数据库已存在但缺少 `panel-build.json`），会
自动把 `config/` 和 `data/` 快照到 `backup/<时间>/`，日志被排除。

nginx 切换：

```bash
mv /root/nginx/conf.d/hs-admin.conf.new /root/nginx/conf.d/hs-admin.conf
docker exec nginx nginx -t
docker exec nginx nginx -s reload
```

### 4. 起来之后必须验证

```bash
docker exec hs-admin headscale version                       # 期望的 commit
docker logs hs-admin 2>&1 | grep -i 'backed up'              # 有备份记录
docker logs hs-admin 2>&1 | grep -iE 'level":"(error|fatal)'  # 期望为空
curl -sk -o /dev/null -w '%{http_code}\n' https://<面板域名>/web/        # 200
curl -sk -o /dev/null -w '%{http_code}\n' https://<面板域名>/api/web/me  # 401
curl -sk -o /dev/null -w '%{http_code}\n' https://<面板域名>/health      # 200
ss -tn state established '( sport = :8080 )' | wc -l          # 节点长连接数
```

节点回连看 8080 的 established 连接数，或从面板「节点」页看在线状态。
面板登录必须人工点一次——登录接口要验证码，脚本 POST 一定失败。

### 5. 回滚

```bash
docker compose -f docker-compose.yaml down
cp -a docker-compose.yaml.pre-<版本>.<ts> docker-compose.yaml
cp backup/<时间>/data/db.sqlite data/db.sqlite
rm -f data/db.sqlite-wal data/db.sqlite-shm
cp -a backup/<时间>/config/. config/
docker compose -f docker-compose.yaml up -d
docker exec nginx nginx -s reload   # nginx 配置也还原
```

旧版（v5.7）回滚还需要恢复 `app` 挂载和 Flask 的环境变量，用
`docker-compose.yaml.pre-*` 直接覆盖。

## 跨 headscale 版本：先用真库副本演练

面板版本沿 headscale 版本走（v5.x ↔ v0.29.x-hs），升级面板常常连带 schema
迁移。生产库上失败代价大，先拿副本在测试机验：

```bash
# 1) 生产上做一致性快照（只读，不锁库）
python3 -c "
import sqlite3
s=sqlite3.connect('file:'+__import__('os').path.expanduser('~/hs-admin/data/db.sqlite')+'?mode=ro', uri=True)
d=sqlite3.connect('/tmp/prod-snap/db.sqlite'); s.backup(d)"

# 2) 连同基线一起带走：各表行数、PRAGMA table_info(users) 列名、
#    migrations 条数与末条
# 3) 测试机上用新镜像里的 headscale 对着副本跑一次 serve
# 4) 逐表比对，确认只有 migrations / database_versions 变化
```

## 坑

- **同名 tag 的镜像缓存**：生产 `docker pull` 可能仍拿到旧 digest，
  `up -d` 不会重建容器。按 digest 显式拉取，再 `docker tag` 成本地 tag，
  最后 `up -d --force-recreate`。判断版本以
  `docker exec hs-admin headscale version` 为准，别看 Up 时间。
- **nginx reload 后的短暂 502**：旧 worker 退出前仍会处理残余请求，约 2 秒。
  重试即可，或直接 `docker restart nginx`。
- **`panel_settings.yaml` 的值要加引号**：`on` 不加引号会被 YAML 当布尔，
  整份设置解析失败。
- **备份路径**：`backup/<时间>/` 与 `config/`、`data/` 并排。若 compose 缺少
  `backup` 挂载，程序会退回 `data/backup/` 并告警——那份会随容器重建丢失。
- **停机后节点**：headscale 收 SIGTERM 优雅退出，节点自动重连，通常 10 秒内。
- 同机还跑着其它服务（nginx、数据库、自建应用），**停机窗口里别碰别的容器**。

相关：[[v5.8-upgrade-2026-11-29]]、[[headscale-hot-swap-deploy-gotchas]]、
[[admin-pro-frontend-hot-reload]]
