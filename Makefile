# 订单服务 Makefile
#
# 注意：本 Makefile 主要为 Linux/macOS 环境设计。
# 在 Windows 上，部分命令（如 clean、run-slave）需使用对应版本。
# 请参考 README.md 中的 Windows 特定说明。

# 环境变量
APP_NAME = order-service
IMAGE_NAME = $(APP_NAME):latest
K8S_NAMESPACE = default

# 数据库默认配置
DB_USER ?= czh
DB_PASSWORD ?= czh20040301
DB_HOST ?= localhost
DB_PORT ?= 5432
DB_NAME ?= order_db
DATABASE_URL ?= postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable
DB_LOG_LEVEL ?= info

# ===================================
# Go 相关目标
# ===================================

# 编译应用
build:
	go build -o $(APP_NAME) main.go

# 运行服务（默认参与领导选举）
run:
	DATABASE_URL=$(DATABASE_URL) DB_LOG_LEVEL=$(DB_LOG_LEVEL) go run main.go

# Linux/macOS: 以从节点模式运行
run-slave:
	INSTANCE_TYPE=slave DATABASE_URL=$(DATABASE_URL) DB_LOG_LEVEL=$(DB_LOG_LEVEL) go run main.go

# Windows CMD: 以从节点模式运行
run-slave-cmd:
	set INSTANCE_TYPE=slave && set DATABASE_URL=$(DATABASE_URL) && set DB_LOG_LEVEL=$(DB_LOG_LEVEL) && go run main.go

# Windows PowerShell: 以从节点模式运行
run-slave-ps:
	pwsh -Command "$$env:INSTANCE_TYPE='slave'; $$env:DATABASE_URL='$(DATABASE_URL)'; $$env:DB_LOG_LEVEL='$(DB_LOG_LEVEL)'; go run main.go"


# ===================================
# Docker 相关目标
# ===================================

# 构建 Docker 镜像
docker-build:
	docker build -t $(IMAGE_NAME) .

# 本地开发运行（不参与选举）
docker-run-dev: docker-build
	docker run -p 8080:8080 \
		-e DATABASE_URL=$(DATABASE_URL) \
		-e DB_LOG_LEVEL=$(DB_LOG_LEVEL) \
		--name $(APP_NAME)-dev \
		$(IMAGE_NAME)

# 运行参与领导选举的主节点实例
docker-run-primary: docker-build
	docker run -p 8080:8080 \
		-e DATABASE_URL=$(DATABASE_URL) \
		-e DB_LOG_LEVEL=$(DB_LOG_LEVEL) \
		-e ENABLE_LEADER_ELECTION=true \
		--name $(APP_NAME)-primary \
		$(IMAGE_NAME)

# 运行从节点实例（强制为从）
docker-run-slave: docker-build
	docker run -p 8081:8080 \
		-e DATABASE_URL=$(DATABASE_URL) \
		-e DB_LOG_LEVEL=$(DB_LOG_LEVEL) \
		-e INSTANCE_TYPE=slave \
		--name $(APP_NAME)-slave \
		$(IMAGE_NAME)

# 停止并删除所有相关容器
docker-stop:
	docker stop $(APP_NAME)-dev 
	docker stop $(APP_NAME)-primary 
	docker stop $(APP_NAME)-slave 
	docker rm $(APP_NAME)-dev 
	docker rm $(APP_NAME)-primary 
	docker rm $(APP_NAME)-slave 


# ===================================
# Kubernetes 相关目标
# ===================================

# 应用 PostgreSQL 配置
k8s-apply-postgres:
	kubectl apply -f yaml/postgresql-secret.yaml
	kubectl apply -f yaml/postgresql-service.yaml
	kubectl apply -f yaml/postgresql-statefulset.yaml

# 应用数据库初始化 Job
k8s-apply-init-db:
	kubectl apply -f yaml/init-db-job.yaml

# 应用所有 K8s 配置文件（包括 PostgreSQL）
k8s-apply-all: 
	kubectl apply -f yaml/postgresql-secret.yaml
	kubectl apply -f yaml/postgresql-service.yaml
	kubectl apply -f yaml/postgresql-statefulset.yaml
	kubectl apply -f yaml/init-db-job.yaml
	kubectl apply -f yaml/order-configmap.yaml
	kubectl apply -f yaml/order-deployment.yaml
	kubectl apply -f yaml/order-service.yaml
	kubectl apply -f yaml/order-ingress.yaml
	kubectl apply -f yaml/rbac.yaml

# 单独应用配置
k8s-apply-config:
	kubectl apply -f yaml/order-configmap.yaml

k8s-apply-deployment: k8s-apply-config
	kubectl apply -f yaml/order-deployment.yaml

k8s-apply-service:
	kubectl apply -f yaml/order-service.yaml

k8s-apply-ingress:
	kubectl apply -f yaml/order-ingress.yaml

k8s-apply-rbac:
	kubectl apply -f yaml/rbac.yaml

# 部署所有组件（按依赖顺序，包括 PostgreSQL）
k8s-deploy-all: k8s-apply-postgres
	sleep 10 # 等待 PostgreSQL 服务启动
	kubectl apply -f yaml/init-db-job.yaml
	sleep 5 # 等待数据库初始化
	k8s-apply-deployment k8s-apply-service k8s-apply-ingress k8s-apply-rbac

# 删除 PostgreSQL 相关资源
k8s-delete-postgres:
	kubectl delete -f yaml/init-db-job.yaml 
	kubectl delete -f yaml/postgresql-statefulset.yaml 
	kubectl delete -f yaml/postgresql-service.yaml 
	kubectl delete -f yaml/postgresql-secret.yaml 

# 删除所有 K8s 资源
k8s-delete-all: 
	kubectl delete -f yaml/postgresql-secret.yaml
	kubectl delete -f yaml/postgresql-statefulset.yaml
	kubectl delete -f yaml/postgresql-service.yaml
	kubectl delete -f yaml/init-db-job.yaml 
	kubectl delete -f yaml/order-ingress.yaml 
	kubectl delete -f yaml/order-configmap.yaml 
	kubectl delete -f yaml/order-deployment.yaml 
	kubectl delete -f yaml/order-service.yaml 
	kubectl delete -f yaml/rbac.yaml  

k8s-set-image: # 更新order-service使用的镜像（镜像名不变），触发滚动更新策略
	kubectl set image deployment/order-service order-service=crpi-tcnuencv1iecgx03.cn-hangzhou.personal.cr.aliyuncs.com/czh_k8s/order-service:leader-elec

# 查看 K8s 资源状态
k8s-status-all:
	kubectl get pods,services,deployments,ingresses,statefulsets,jobs -n default

# 查看所有组件日志
k8s-logs-all:
	kubectl logs -l app=order-service --tail=100
	kubectl logs -l app=postgresql --tail=100

# 查看 PostgreSQL 状态
k8s-status-postgres:
	kubectl get pods -l app=postgresql
	kubectl get services -l app=postgresql
	kubectl get pvc -l app=postgresql
	kubectl get secret postgresql-secret

# 查看组件状态（应用服务）
k8s-status:
	kubectl get pods -l app=$(APP_NAME)
	kubectl get services -l app=$(APP_NAME)
	kubectl get ingresses -l app=$(APP_NAME)

# 查看主节点日志（最新一个 Pod）
k8s-logs-primary:
	@POD=$$(kubectl get pods -l app=$(APP_NAME) -o jsonpath='{.items[0].metadata.name}') && \
	if [ -n "$$POD" ]; then \
		echo "查看主节点日志 (Pod: $$POD)"; \
		kubectl logs -f $${POD}; \
	else \
		echo "未找到 $(APP_NAME) 的 Pod"; \
	fi

# 查看从节点日志（提示用户过滤关键字）
k8s-logs-slave:
	@echo "💡 提示：从节点日志包含 'follower' 或 '从节点' 关键字"
	@echo "运行以下命令查看实时日志并过滤："
	@echo ""
	@echo "kubectl logs -f deployment/$(APP_NAME) | grep -E 'follower|从节点'"
	@echo ""

# 查看 PostgreSQL 日志
k8s-logs-postgres:
	@POD=$$(kubectl get pods -l app=postgresql -o jsonpath='{.items[0].metadata.name}') && \
	if [ -n "$$POD" ]; then \
		echo "查看 PostgreSQL 日志 (Pod: $$POD)"; \
		kubectl logs -f $${POD}; \
	else \
		echo "未找到 PostgreSQL 的 Pod"; \
	fi


# ===================================
# 清理目标
# ===================================

# Linux/macOS: 清理编译产物
clean:
	rm -f $(APP_NAME)

# Windows: 清理编译产物
clean-windows:
	del $(APP_NAME).exe


# ===================================
# 帮助信息
# ===================================

# 显示帮助信息
help:
	@echo ""
	@echo "📦 订单服务 Makefile 帮助信息"
	@echo "--------------------------------------------------"
	@echo ""
	@echo "🐘 PostgreSQL 相关命令:" 
	@echo "  make k8s-apply-postgres   - 应用 PostgreSQL 配置文件" 
	@echo "  make k8s-apply-init-db    - 应用数据库初始化 Job" 
	@echo "  make k8s-status-postgres  - 查看 PostgreSQL 状态" 
	@echo "  make k8s-logs-postgres    - 查看 PostgreSQL 日志" 
	@echo "  make k8s-delete-postgres  - 删除 PostgreSQL 相关资源" 
	@echo ""
	@echo "🚀 Go 相关命令:"
	@echo "  make build                - 编译 Go 应用"
	@echo "  make run                  - 运行服务（参与领导选举）"
	@echo "  make run-slave            - Linux/macOS: 以从节点模式运行"
	@echo "  make run-slave-cmd        - Windows CMD: 以从节点模式运行"
	@echo "  make run-slave-ps         - Windows PowerShell: 以从节点模式运行"
	@echo ""
	@echo "🐋 Docker 相关命令:"
	@echo "  make docker-build         - 构建 Docker 镜像"
	@echo "  make docker-run-dev       - 运行开发容器（不参与选举）"
	@echo "  make docker-run-primary   - 运行主节点容器（参与选举）"
	@echo "  make docker-run-slave     - 运行从节点容器（强制为从）"
	@echo "  make docker-stop          - 停止并删除所有相关容器"
	@echo ""
	@echo "☸️  Kubernetes 相关命令:"
	@echo "  make k8s-apply-all        - 应用所有 K8s 配置文件"
	@echo "  make k8s-deploy-all       - 部署所有组件（按依赖顺序）"
	@echo "  make k8s-delete-all       - 删除所有 K8s 组件"
	@echo "  make k8s-status           - 查看 Pod、Service、Ingress 状态"
	@echo "  make k8s-logs-primary     - 查看主节点日志（第一个 Pod）"
	@echo "  make k8s-logs-slave       - 查看从节点日志提示（支持 grep 过滤）"
	@echo ""
	@echo "🧹 清理命令:"
	@echo "  make clean                - 清理 Linux/macOS 编译产物"
	@echo "  make clean-windows        - 清理 Windows 编译产物"
	@echo ""
	@echo "📌 其他:"
	@echo "  make help                 - 显示此帮助信息"
	@echo ""

# 默认目标
.PHONY: build run run-slave run-slave-cmd run-slave-ps \
	docker-build docker-run-dev docker-run-primary docker-run-slave docker-stop \
	k8s-apply-all k8s-apply-config k8s-apply-deployment k8s-apply-service \
	k8s-apply-ingress k8s-apply-rbac k8s-deploy-all k8s-delete-all k8s-status \
	k8s-logs-primary k8s-logs-slave k8s-apply-postgres k8s-apply-init-db \
	k8s-status-postgres k8s-logs-postgres k8s-delete-postgres \
	clean clean-windows help