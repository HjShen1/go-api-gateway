# 多阶段构建（multi-stage build）：
#
# 第一阶段：用完整的 Go 镜像编译出二进制文件
# 第二阶段：只把二进制文件复制到极小的基础镜像里
#
# 好处：最终镜像不包含 Go 工具链、源码、依赖缓存，
# 体积从几百 MB 降到几 MB，安全攻击面也更小。

# ── 第一阶段：编译 ─────────────────────────────────────────────────
FROM golang:alpine AS builder

WORKDIR /app

# 先只复制 go.mod 和 go.sum，下载依赖。
# 这样只要依赖没变，Docker 会复用这一层缓存，不需要每次重新下载。
COPY go.mod go.sum ./
RUN go mod download

# 再复制源码并编译
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o gateway ./cmd/gateway
RUN CGO_ENABLED=0 GOOS=linux go build -o mockservice ./cmd/mockservice

# ── 第二阶段：运行 ─────────────────────────────────────────────────
FROM alpine:3.19

WORKDIR /app

# 从第一阶段只复制编译好的二进制文件
COPY --from=builder /app/gateway .
COPY --from=builder /app/mockservice .

EXPOSE 8080 9090
