# 项目启动指南

本文档详细说明如何在本地开发环境和Kubernetes环境下启动和运行项目。

## 前提条件

在开始之前，请确保已安装以下工具：

1. **Go开发环境** - 版本 1.23 或更高（用于本地开发）
2. **Docker** - 用于构建和运行容器
3. **Kubernetes集群** - 如Minikube、Docker Desktop Kubernetes或云Kubernetes集群
4. **kubectl** - Kubernetes命令行工具
5. **PostgreSQL数据库** - 本地开发时可以安装或使用Docker运行

## 本地开发环境

### 1. 启动本地PostgreSQL

**方法1: 使用Docker运行PostgreSQL**
```bash
# 运行PostgreSQL容器
docker run --name postgres -p 5432:5432 \
  -e POSTGRES_USER=czh \
  -e POSTGRES_PASSWORD=czh20040301 \
  -e POSTGRES_DB=order_db \
  -d postgres:14-alpine
```

**方法2: 安装本地PostgreSQL**

按照PostgreSQL官方文档安装后，创建数据库和用户：
```sql
CREATE USER czh WITH PASSWORD 'czh20040301';
CREATE DATABASE order_db OWNER czh;
```

### 2. 编译和运行应用（直接运行）

**编译应用**
```bash
make build
```

**运行应用**
```bash
make run
```

这将使用环境变量中配置的默认数据库连接信息启动服务。

### 3. 使用Docker运行（本地开发模式）

**构建Docker镜像并运行开发容器**
```bash
make docker-run-dev
```

这个命令会：
- 构建Docker镜像
- 运行容器并映射8080端口
- 配置数据库连接信息

## Kubernetes环境

### 1. 部署PostgreSQL服务

可以单独部署PostgreSQL服务：
```bash
make k8s-apply-postgres
```

这将创建：
- PostgreSQL Secret（存储凭证）
- PostgreSQL Service（服务发现）
- PostgreSQL StatefulSet（持久化部署）

### 2. 初始化数据库

```bash
make k8s-apply-init-db
```

这个命令会创建一个Job来初始化数据库表结构。

### 3. 部署订单服务

**完整部署（包括PostgreSQL）**
```bash
make k8s-deploy-all
```

这个命令会：
1. 首先部署PostgreSQL服务
2. 等待10秒让PostgreSQL启动
3. 运行数据库初始化Job
4. 等待5秒让初始化完成
5. 部署订单服务的配置、部署、服务等资源

**单独部署应用服务**
如果PostgreSQL已经部署好了，可以只部署应用服务：
```bash
make k8s-apply-deployment
make k8s-apply-service
```

### 4. 查看服务状态

**查看PostgreSQL状态**
```bash
make k8s-status-postgres
```

**查看应用服务状态**
```bash
make k8s-status
```

### 5. 查看日志

**查看主节点日志**
```bash
make k8s-logs-primary
```

**查看从节点日志**
```bash
make k8s-logs-slave
```

**查看PostgreSQL日志**
```bash
make k8s-logs-postgres
```

### 6. 清理资源

**删除所有资源**
```bash
make k8s-delete-all
```

**仅删除PostgreSQL相关资源**
```bash
make k8s-delete-postgres
```

## 启动流程图

```
┌─────────────────────┐     ┌─────────────────────┐
│                     │     │                     │
│ 1. 启动PostgreSQL   │────▶│ 2. 初始化数据库     │
│                     │     │                     │
└─────────────────────┘     └─────────────────────┘
                                      │
                                      ▼
                              ┌─────────────────────┐
                              │                     │
                              │ 3. 部署订单服务     │
                              │                     │
                              └─────────────────────┘
                                      │
                                      ▼
                              ┌─────────────────────┐
                              │                     │
                              │ 4. 验证服务状态     │
                              │                     │
                              └─────────────────────┘
```

## 环境变量说明

| 环境变量名 | 描述 | 默认值 |
|------------|------|--------|
| `DATABASE_URL` | PostgreSQL数据库连接URL | `postgres://czh:czh20040301@localhost:5432/order_db?sslmode=disable` |
| `DB_LOG_LEVEL` | 数据库日志级别 | `info` |
| `ENABLE_LEADER_ELECTION` | 是否启用领导选举 | `true` (K8s环境) |
| `INSTANCE_TYPE` | 实例类型（仅用于强制从节点模式） | 未设置（自动确定） |
| `RUN_INIT_DB` | 是否运行数据库初始化 | `false` |

## 常见问题排查

1. **数据库连接失败**
   - 检查PostgreSQL是否正常运行
   - 验证数据库凭证是否正确
   - 检查`DATABASE_URL`环境变量配置
   - 查看应用日志获取详细错误信息

2. **服务无法启动**
   - 检查Kubernetes资源状态：`kubectl get pods`
   - 查看Pod日志：`kubectl logs <pod-name>`
   - 检查事件：`kubectl describe pod <pod-name>`

3. **领导选举不工作**
   - 确保RBAC配置正确：`make k8s-apply-rbac`
   - 检查服务账户权限
   - 查看日志中的选举相关信息

## 更多命令

查看完整的命令列表：
```bash
make help
```

这将显示所有可用的Make命令及其说明，包括Go相关、Docker相关和Kubernetes相关的命令。