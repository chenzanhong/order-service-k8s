# 使用 Go 1.23 Alpine 镜像
FROM golang:1.23-alpine AS builder

# 设置工作目录
WORKDIR /app

# 复制依赖文件
COPY go.mod go.sum ./

# 设置国内 Go 模块代理（解决网络问题）
ENV GOPROXY=https://goproxy.cn,direct

# 下载依赖（这一步会被缓存）
RUN go mod download

# 复制源代码（代码变更不会影响依赖缓存）
COPY . .

# 构建二进制文件（静态链接，适合 Alpine）
# 使用 '.' 编译当前目录下的所有 Go 文件
RUN CGO_ENABLED=0 GOOS=linux go build -o order-service .

# 最终镜像（轻量级）
FROM alpine:latest

# 安装证书（用于 HTTPS 请求）
RUN apk --no-cache add ca-certificates

# 设置工作目录
WORKDIR /root/

# 从 builder 阶段复制二进制文件
COPY --from=builder /app/order-service .

# 添加一个环境变量来区分主从实例
# ENV INSTANCE_TYPE=primary

# 暴露端口
EXPOSE 8080

# 启动命令
CMD ["./order-service"]