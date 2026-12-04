# 第一阶段：构建 headscale 二进制
#
# 源码是仓库里的 headscale/ 子树，不再从 GitHub Release 下载。这样镜像里的
# headscale 和面板代码永远出自同一个 commit —— 以前那个 pin 的 URL 一旦忘了
# 跟着改，面板发了新的 CreateUserRequest 字段而二进制还是旧的，注册接口就会
# 直接 400，而且报的是 protojson 的 unknown field，看不出是版本没对齐。
#
# 这棵子树怎么来的、上游怎么同步，见 headscale/MERGING-UPSTREAM.md。
# 多架构：构建阶段固定跑在构建机架构上，用 GOOS/GOARCH 交叉编译目标架构；
# 只有最后的运行阶段取目标架构。这样 x86 上出 arm64 镜像不需要 QEMU 跑 Go。
FROM --platform=$BUILDPLATFORM golang:1.27.3 AS hs-builder

WORKDIR /src

ARG TARGETOS
ARG TARGETARCH

# 先只拷依赖清单：Go 模块层和源码层分开缓存，改面板代码不会让这一层失效。
# 镜像 tag 要 >= go.mod 的 go 指令（上游 v0.29.7 起是 1.27.3），否则构建时
# 还得联网取工具链，而构建上下文里没有代理。
#
# 曾经不能升到 Go 1.27：1.27 的 encoding/json 开始拒绝不认识的 tag 选项，而
# 旧版 tailcfg 的 SSHAction 用的是 `json:"sessionDuration,omitempty,format:nano"`
# —— format:nano 是 tailscale 自己编码器的扩展，标准库只是以前忽略它。
# 用 1.27 编出来，只要策略里有 ssh 规则，poll.go 的 json.Marshal 就会
# 报 "unsupported `format` tag option"，map response 发不出去，SSH ACL
# 整体失效（servertest 里 4 个 SSH 测试全挂，非 SSH 的全绿）。
#
# 上游 v0.29.7 把 tailscale.com 升到 v1.104.4，该字段已改成
# `json:"sessionDuration,omitempty"`，这个限制随之解除，go.mod 也因此
# 要求 1.27.3。升级 Go 版本前仍然先用 servertest 的 SSH 用例做哨兵。
COPY headscale/go.mod headscale/go.sum ./
# GOPROXY 可以用 --build-arg 覆盖：CI 走官方，本机构建时传 goproxy.cn 更快。
ARG GOPROXY=https://proxy.golang.org,direct
RUN GOPROXY="$GOPROXY" go mod download

COPY headscale/ ./

# 这一层只为把 GOCACHE 填满，产出丢进 /dev/null。它**必须待在下面那两行 ARG 之前**，
# 因为 BuildKit 会把 ARG 的值算进 RUN 那层的缓存键 —— HS_BUILD_TIME 每次 CI 都不一样，
# 带 stamp 的那次编译因此永远命不中缓存。实测（2026-10-05）：源码一个字不动、只把
# HS_BUILD_TIME 挪一秒，上面 `COPY headscale/` 是 CACHED，带 -ldflags 的那次照样
# 重编 44.7s。
#
# 有了这一层，链接那次拿到的是内容寻址的编译缓存：-ldflags 只影响链接，包编译与它
# 无关。实测 headscale 源码没改时，带 stamp 的那次从 44.7s 降到 2.4s，产物 sha256
# 与不加这一步逐字节相同；源码改了也只是多这一次暖层（~45s），总代价 +3s 左右。
#
# CGO_ENABLED 必须和下面那次显式一致：编译缓存的键含编译环境，不一致就全落空，
# 变成白编一遍。
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -o /dev/null ./cmd/headscale

# 二进制要报的 commit 和 build time。CI（.github/workflows/main.yml）从
# github.sha 和构建那一刻取；直接 docker build 不传就是 unknown —— 构建上下文
# 里没有 .git，没得可查，unknown 是诚实的答案。
ARG HS_COMMIT=unknown
ARG HS_BUILD_TIME=unknown

# 参数 -s -w 与 headscale/.github/workflows/build-runyf.yml 里原来的发布构建一致。
# 那个 workflow 在面板仓库里是失效的（GitHub 只读仓库根目录的
# .github/workflows/），留着只是为了以后 subtree pull 上游时不冲突。
#
# 版本号继承上游：CHANGELOG.md 顶部那个 `## x.y.z` 就是上游最新一次发布，
# `git subtree pull` 之后它自动就是对的，没有需要手工维护的版本号。后面缀
# `-hs`：这棵树里的 headscale 是改过的（多用户路由隔离、users 表扩展列等），
# 面板一直用 `vX.Y.Z-hs` 把这个先后关系标出来。

# 这三个值非用 -ldflags 打进去不可：构建上下文里没有 .git（.dockerignore 排掉了），
# Go 的 VCS stamping 什么都拿不到，ReadBuildInfo 只报 (devel)，二进制于是
# 自称 dev、commit 和 build time 都是 unknown，而 headscale 对 dev 是跳过数据库
# 版本校验的 —— 那道校验会一直睡着。
#
# 末尾三行 grep 是自检。链接器对打不中的 -X 是静默忽略的（headscale 的
# Makefile:45 就有一个这样的死参数），不验一下就会悄悄退回「镜像里的二进制
# 自称 dev」。用 -x 而不是 -q，免得 commit 那种短值匹配到别的行上去。
RUN VERSION=$(sed -nE 's/^## ([0-9]+\.[0-9]+\.[0-9]+).*/\1/p' CHANGELOG.md | head -1) \
    && test -n "$VERSION" \
    && test -n "$HS_COMMIT" \
    && test -n "$HS_BUILD_TIME" \
    && PKG=github.com/juanfont/headscale/hscontrol/types \
    && HS_VERSION="v$VERSION-hs" \
    && echo "headscale $HS_VERSION, commit $HS_COMMIT, built $HS_BUILD_TIME" \
    && CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build \
        -ldflags="-s -w -X $PKG.Version=$HS_VERSION -X $PKG.Commit=$HS_COMMIT -X $PKG.BuildTime=$HS_BUILD_TIME" \
        -o /headscale ./cmd/headscale \
    && if [ "$TARGETARCH" = "$(go env GOHOSTARCH)" ]; then \
         /headscale version > /tmp/stamp \
         && grep -qx "headscale version $HS_VERSION" /tmp/stamp \
         && grep -qx "commit: $HS_COMMIT" /tmp/stamp \
         && grep -qx "build time: $HS_BUILD_TIME" /tmp/stamp; \
       else \
         grep -aq "$HS_VERSION" /headscale \
         && grep -aq "$HS_COMMIT" /headscale \
         && grep -aq "$HS_BUILD_TIME" /headscale; \
       fi

# 只用来把上面那个二进制原样取出来的空壳阶段，CI 挂在 Release 上：
#
#   docker buildx build --target hs-binary --output type=local,dest=dist .
#
# 走这条路而不是在 workflow 里另写一段 go build，是为了让「版本号怎么取、
# -ldflags 怎么拼」只有这一处定义 —— 发到 Release 上的 headscale 和镜像里跑的
# 那个必然是同一次构建。scratch 阶段里只有这一个文件，所以 type=local 导出的
# 就是它一个，不会把整个 golang 基础镜像的文件系统拖出来。
#
# **这一段必须留在最终的面板镜像阶段之前**：Dockerfile 的最后一个 FROM 就是
# 默认构建目标，挪到文件末尾会让不带 --target 的 `docker build` 转去构建它。
#
# 导出的是目标架构的二进制；多架构构建时每个平台各导一份。scratch 阶段里只有
# 这一个文件，所以 type=local 导出的就是它一个，不会把整个 golang 基础镜像的
# 文件系统拖出来。
# 前端构建：Vue 3 + Element Plus，产物给运行阶段当内置前端
FROM --platform=$BUILDPLATFORM node:22-slim AS web-builder

WORKDIR /web

COPY frontend/package.json frontend/package-lock.json* ./

ARG NPM_REGISTRY=https://registry.npmmirror.com
RUN npm config set registry "$NPM_REGISTRY" && npm install --no-audit --no-fund

# 面板版本号：根目录 VERSION 同步进前端构建，控制台「服务状态」显示它
COPY VERSION ./VERSION

COPY frontend/ ./
RUN npm run build

FROM scratch AS hs-binary
COPY --from=hs-builder /headscale /headscale

# 运行阶段：只跑 headscale，没有任何启动脚本。
#
# 首次启动的初始化由 headscale 自己做（cmd/headscale/cli/config_bootstrap.go）：
# /etc/headscale 里没有 config.yaml 时，把 /etc/headscale-default 下的模板复制
# 过去；日志除 stdout 外再写一份 /var/lib/headscale/headscale.log（面板的日志
# 弹窗读它）。数据库迁移前的自动备份也在 hscontrol/db 里完成。
FROM ubuntu:24.04

RUN apt-get update && \
    apt-get install --no-install-recommends -y \
        ca-certificates \
        tzdata && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

COPY --from=hs-builder /headscale /usr/local/bin/headscale

# 出厂模板：只在 /etc/headscale 还没配置时被复制过去
COPY config-example.yaml /etc/headscale-default/config.yaml
COPY derp-example.yaml /etc/headscale-default/derp.yaml
COPY acl-example.hujson /etc/headscale-default/acl.hujson

# 内置前端：/var/lib/headscale/web 为空时由 WebStatic 直接回落到这里
COPY --from=web-builder /web/dist /web-dist

RUN mkdir -p /var/lib/headscale /etc/headscale

EXPOSE 8080
EXPOSE 3478/udp

ENTRYPOINT ["/usr/local/bin/headscale"]
CMD ["serve"]
