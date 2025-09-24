# PostgreSQL数据库配置说明

本文档说明如何在Kubernetes环境中添加和配置PostgreSQL数据库服务，以及相关配置文件的用途。

## 配置文件列表

已创建的PostgreSQL相关配置文件：

1. `postgresql-secret.yaml` - 存储数据库凭证的Secret
2. `postgresql-statefulset.yaml` - PostgreSQL数据库的StatefulSet部署配置
3. `postgresql-service.yaml` - PostgreSQL服务发现配置

## 配置文件说明

### postgresql-secret.yaml

该文件存储PostgreSQL的敏感信息：
- 数据库用户名
- 数据库密码
- 数据库名称

注意：
- 文件中的值是经过base64编码的
- 实际部署时应替换为安全的凭证
- 可以使用`echo -n 'your-value' | base64`命令生成编码值

### postgresql-statefulset.yaml

该文件定义PostgreSQL的持久化部署：
- 使用PostgreSQL 14 Alpine镜像
- 配置了持久化存储（1Gi）
- 设置了资源限制和请求
- 包含健康检查和就绪检查
- 通过StatefulSet保证稳定的Pod标识和存储

### postgresql-service.yaml

该文件创建Headless Service，用于PostgreSQL服务发现：
- 提供稳定的DNS名称 `postgresql.default.svc.cluster.local`
- 连接端口5432
- Headless模式适合StatefulSet使用

## 添加新的PostgreSQL服务步骤

要在您的环境中部署PostgreSQL服务，请按照以下步骤操作：

1. **应用Secret配置**
   ```bash
   kubectl apply -f postgresql-secret.yaml
   ```

2. **应用Service配置**
   ```bash
   kubectl apply -f postgresql-service.yaml
   ```

3. **应用StatefulSet配置**
   ```bash
   kubectl apply -f postgresql-statefulset.yaml
   ```

4. **验证PostgreSQL服务**
   ```bash
   kubectl get pods -l app=postgresql
   kubectl get svc postgresql
   kubectl get pvc -l app=postgresql
   ```

5. **运行数据库初始化Job**
   ```bash
   kubectl apply -f init-db-job.yaml
   ```

6. **部署应用服务**
   ```bash
   kubectl apply -f order-deployment.yaml
   ```

## 生产环境建议

在生产环境中部署时，建议进行以下优化：

1. **使用更安全的Secret管理**
   - 考虑使用Kubernetes Secrets或外部Secret管理工具
   - 不在配置文件中硬编码凭证

2. **调整存储配置**
   - 根据实际数据量需求增加存储大小
   - 使用高性能存储类型

3. **配置数据库备份**
   - 实现定期备份策略
   - 考虑使用PostgreSQL流复制实现高可用

4. **优化资源配置**
   - 根据实际负载调整CPU和内存限制

5. **启用SSL连接**
   - 在生产环境中配置SSL加密连接
   - 将`sslmode`从`disable`改为更安全的选项

## 故障排查

如果遇到连接问题，请检查以下几点：

1. PostgreSQL Pod是否正常运行
2. Service是否正确创建和映射
3. 环境变量`DATABASE_URL`配置是否正确
4. 数据库凭证是否与Secret中的值匹配
5. 检查应用程序日志获取详细错误信息

通过以上配置，您的应用程序将能够连接到新部署的PostgreSQL服务并使用持久化存储。