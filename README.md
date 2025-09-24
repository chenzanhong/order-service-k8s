# 订单服务 (Order Service)

这是一个使用Gin框架构建的简单订单服务，展示了如何在Kubernetes环境中实现领导选举（Leader Election）模式，确保在多副本部署时只有一个实例处理写操作。

## 环境兼容性说明

本项目在Windows、Linux和macOS环境下均可运行。本文档提供了针对不同操作系统的具体操作指南。

## 功能特性

- **领导选举机制**: 使用Kubernetes Leases实现动态领导选举，确保只有一个主节点处理写操作
- **基本CRUD API**: 创建、获取、更新和删除订单
- **容器化**: 使用Docker进行容器化
- **Kubernetes部署**: 提供完整的K8s配置文件
- **健康检查**: 包含健康检查端点
- **动态路由注册**: 只有成为领导者的实例才会注册写操作路由
- **GORM ORM**: 集成GORM作为ORM框架，简化数据库操作
- **PostgreSQL支持**: 使用PostgreSQL作为持久化存储



本项目支持三种方式运行：

## 一、本地开发

### 前提条件
- Go 1.23 或更高版本
- PostgreSQL数据库（本地开发时需要安装或使用Docker运行）

### 安装依赖

```bash
# 下载依赖
go mod download
```

### 数据库配置
在运行服务前，需要配置数据库连接。默认情况下，服务会尝试连接到PostgreSQL数据库。

#### 使用.env文件配置（本地运行时才需要，k8s部署运行时用不到）
项目支持通过.env文件设置环境变量，这是本地开发的推荐方式。项目根目录下已提供了.env文件模板.env.example，您可以根据需要修改，然后删除文件后缀.example：

```bash
# .env文件内容示例
POSTGRES_USER=postgres
POSTGRES_PASSWORD=password
POSTGRES_HOST=localhost
POSTGRES_PORT=5432
POSTGRES_DB=orders
RUN_INIT_DB=true
# 开发时禁用 Leader Election
ENABLE_LEADER_ELECTION=false
POD_NAME=my-local-instance
```

服务会在启动时自动加载.env文件中的配置，无需手动设置环境变量。

#### 使用Docker运行PostgreSQL
如果本地没有安装PostgreSQL，可以使用Docker快速启动一个实例：
```bash
docker run --name postgres -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=password -e POSTGRES_DB=orders -p 5432:5432 -d postgres:14
```

### 本地运行

#### 使用.env文件（推荐）
项目会自动加载根目录下的.env文件，因此您只需确保.env文件中的配置正确，然后直接运行服务即可：

```bash
# 在 Linux/macOS 上直接运行
go run .

# 在 Windows 命令提示符中直接运行
go run .

# 在 Windows PowerShell 中直接运行
go run .
```

服务将在 http://localhost:8080 上运行。

## 二、Docker构建

### 前提条件
- Go 1.23 或更高版本
- Docker（用于容器化）
- PostgreSQL数据库（本地开发时需要安装或使用Docker运行）
- 同前面的本地开发，先配置好.env

### 构建镜像
```bash
docker build -t order-service:latest .

```

### 运行容器

运行容器时，需要提供数据库连接信息：

```bash
# 运行默认容器（不启用选举，作为主节点），连接到外部PostgreSQL
docker run -p 8080:8080 \
  -e POSTGRES_USER="postgres" \
  -e POSTGRES_PASSWORD="password" \
  -e POSTGRES_HOST="host.docker.internal" \
  -e POSTGRES_PORT="5432" \
  -e POSTGRES_DB="orders" \
  --name order-service \
  order-service:latest
```

## 三、Kubernetes部署

本项目提供了完整的Kubernetes配置文件，用于部署多副本服务并启用领导选举功能。

### 前提条件
- Go 1.23 或更高版本
- Docker（用于容器化）
- Kubernetes集群（用于部署）
- PostgreSQL数据库（本地开发时需要安装或使用Docker运行）

### 准备步骤
1. **数据库配置** 
- 修改 yaml/postgresql-secret.yaml.example 中的数据库配置，然后删除后缀.example

2. **构建镜像并修改image参数（可选）**
- 构建镜像
```bash
docker build -t order-service:leader-elec .
```
- 如果不是通过 Docker Desktop 运行的k8s集群，需要把构建好的镜像推送到仓库，我自己是推送到阿里云的容器镜像仓库上（具体上传方式可以自行百度）。
- 如果是通过 Docker Desktop 运行的k8s集群，会优先拉取 Docker Desktop 本地构建好的镜像，就无需上传镜像到仓库上。
- 修改 yaml/order-deployment.yaml 和 yaml/init-db-job.yaml中的image为上一步所构建的镜像。
```yaml
      image: crpi-tcnuencv1iecgx03.cn-hangzhou.personal.cr.aliyuncs.com/czh_k8s/order-service:leader-elec
```
- 或者使用我提供的这个镜像

### 部署步骤
- 两种方式
1. **使用Makefile一键部署所有组件**

```bash
make k8s-apply-all
```

2. **手动部署（分步）**

```bash
kubectl apply -f yaml/postgresql-secret.yaml
kubectl apply -f yaml/postgresql-service.yaml
kubectl apply -f yaml/postgresql-statefulset.yaml
kubectl apply -f yaml/init-db-job.yaml
kubectl apply -f yaml/order-configmap.yaml
kubectl apply -f yaml/order-deployment.yaml
kubectl apply -f yaml/order-service.yaml
kubectl apply -f yaml/order-ingress.yaml
kubectl apply -f yaml/rbac.yaml
```

### 验证部署

```bash
# 使用Makefile命令查看状态
make k8s-status-all

# 手动检查所有组件
kubectl get pods -l app=order-service
kubectl get services -l app=order-service
kubectl get ingresses -l app=order-service
kubectl get deployments -l app=order-service
```

### 查看日志

```bash
# 手动查看特定Pod的日志
kubectl logs -f <pod-name>
```

### 删除部署

```bash
# 使用Makefile一键删除
make k8s-delete-all

# 手动删除
kubectl delete -f yaml/
```

### 环境变量配置（Kubernetes）

在Kubernetes环境中，项目通过以下方式管理环境变量：

1. **配置管理**: 
   - 非敏感配置（如应用名称、日志级别、服务器端口）存储在`yaml/order-configmap.yaml`中
   - 敏感信息（如数据库凭证）存储在`yaml/postgresql-secret.yaml`中
   - Pod元数据（如Pod名称、命名空间）从运行时动态获取

2. **关键环境变量**: 
   - **数据库配置**: POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB, POSTGRES_HOST, POSTGRES_PORT
   - **领导选举**: ENABLE_LEADER_ELECTION=true（Kubernetes环境下默认启用）
   - **初始化设置**: RUN_INIT_DB=false（在Kubernetes环境中，数据库初始化由单独的Job完成）
   - **Pod标识**: POD_NAME, POD_NAMESPACE（用于领导选举和日志标识）

3. **环境变量注入**: 
   部署文件`yaml/order-deployment.yaml`中定义了如何从ConfigMap、Secret和Pod元数据中注入环境变量


## 测试服务
- 拉取github上的测试客户端
```bash
git clone https://github.com/chenzanhong/order-service-k8s-client.git
cd order-service-k8s-client
go mod init 
go mod tidy
go run .
# 根据运行后的提示，进行各个API功能的测试

```

## 领导选举机制说明

本项目使用Kubernetes的Lease API实现领导选举，确保在多副本部署中只有一个实例（主节点）可以处理写操作。

- **主节点 (Leader)**: 赢得选举的实例，负责处理所有写操作（创建、更新、删除订单）
- **从节点 (Followers)**: 未赢得选举的实例，只能处理读操作（获取订单列表和单个订单）
- **自动故障转移**: 当主节点失效时，剩余实例会自动重新选举新的主节点
- **动态路由注册**: 实例成为主节点时会自动注册写操作路由，失去领导地位时会自动关闭写操作

## API端点

### 健康检查
- `GET /health` - 检查服务健康状态，返回当前角色（主节点或从节点）
- `GET /ready` - 检查数据库服务是否正常，返回当前角色（主节点或从节点）

### 订单API
- `POST /api/orders` - 创建订单（仅主节点支持）
- `GET /api/orders` - 获取所有订单（所有节点支持）
- `GET /api/orders/:id` - 获取单个订单（所有节点支持）
- `PUT /api/orders/:id` - 更新订单（仅主节点支持）
- `DELETE /api/orders/:id` - 删除订单（仅主节点支持）

## 注意事项

- 本项目使用PostgreSQL作为持久化存储，数据不会因服务重启而丢失
- Ingress配置需要集群中已安装的Ingress控制器（如nginx-ingress）
- 领导选举功能在Kubernetes环境外运行时可能无法正常工作
- 在生产环境中，建议使用Secret存储数据库连接的敏感信息
- 确保所有实例都连接到同一个PostgreSQL数据库，以保证数据一致性

### Windows环境特定说明

1. **安装Kubernetes环境**
   - 在Windows上，建议使用[Docker Desktop](https://www.docker.com/products/docker-desktop)内置的Kubernetes功能

2. **启用Docker Desktop中的Kubernetes**
   - 打开Docker Desktop设置
   - 导航到"Kubernetes"选项卡
   - 勾选"Enable Kubernetes"选项
   - 建议选用Kind创建多个节点的集群
   - 点击"Apply & Restart"


## Makefile命令参考

本项目提供了丰富的Makefile命令，简化开发和部署流程，具体可以查看文件 Makefile
