package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1" // 提供 Kubernetes 资源对象的核心元数据（metadata）结构体和类型定义。
	"k8s.io/client-go/kubernetes"                 // 提供一个完整的 Kubernetes 客户端集合（Clientset），可以用来访问所有标准的 Kubernetes API 资源
	"k8s.io/client-go/rest"                       // 提供与 Kubernetes API Server 进行 HTTP 通信所需的底层配置和传输机制。
	"k8s.io/client-go/tools/clientcmd"            // 用于从本地 kubeconfig 文件（如 ~/.kube/config）加载 *rest.Config，用于外部连接集群
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock" // 为 leaderelection 包提供资源锁的实现方式，即通过哪种 Kubernetes 资源来实现选举锁，如lease、ConfigMap、Endpoint
)

var (
	isLeader    = false
	leaderMutex sync.RWMutex
)

// Order 定义订单的数据模型，用于 GORM 操作
type Order struct {
	ID        int64     `gorm:"column:id;primaryKey" json:"id"`
	ProductID string    `gorm:"column:product_id;type:varchar(50);not null" json:"product_id"`
	Quantity  int       `gorm:"column:quantity;not null" json:"quantity"`
	Amount    float64   `gorm:"column:amount;type:decimal(10,2);not null" json:"amount"`
	Status    string    `gorm:"column:status;type:varchar(20);not null" json:"status"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz;not null" json:"created_at"`
}

// TableName 指定数据库表名
func (Order) TableName() string {
	return "orders"
}

func main() {
	// 加载 .env 文件（开发环境）
	if err := godotenv.Load(); err != nil { // 只加载那些“尚未设置”的环境变量
		fmt.Println("⚠️ 未加载 .env 文件，使用系统环境变量")
	}

	// 初始化数据库连接，添加重试机制
	dbConnected := false
	maxRetries := 2
	currentRetry := 0

	// 首次尝试连接
	if err := ConnDB(); err != nil {
		fmt.Printf("❌ 数据库连接失败: %v\n", err)

		// 重试两次
		for currentRetry < maxRetries {
			currentRetry++
			fmt.Printf("🔄 正在进行第 %d 次重试...\n", currentRetry)
			// 等待1秒后重试
			time.Sleep(time.Second)
			if err := ConnDB(); err == nil {
				dbConnected = true
				break
			} else {
				fmt.Printf("❌ 第 %d 次重试失败: %v\n", currentRetry, err)
			}
		}
	} else {
		dbConnected = true
	}

	if dbConnected {
		fmt.Println("✅ 数据库已成功连接")
	} else {
		fmt.Println("❌ 数据库连接失败，已尝试3次（1次初始+2次重试）")
		// 在实际生产环境中，这里可以选择退出程序
		os.Exit(1)
	}

	// 检查是否是初始化任务，job唯一执行数据库初始化
	runInit := os.Getenv("RUN_INIT_DB")
	if runInit == "true" || runInit == "once" {
		fmt.Println("正在初始化数据库...")
		if err := initDB(); err != nil {
			fmt.Println("数据库初始化失败:", err)
			if runInit == "once" {
				// 如果是 Job 模式，失败则退出
				os.Exit(1)
			}
		} else {
			fmt.Println("✅ 数据库初始化完成")
		}

		// 只有 runInit == "once" 时才退出，为true表示是本地运行
		if runInit == "once" {
			fmt.Println("🔚 初始化完成，即将退出（RUN_INIT_DB=once）")
			os.Exit(0)
		}
	}

	// 初始化雪花ID生成器
	initSnowflake()

	// 创建 Gin 路由器
	router := gin.Default()

	// 健康检查
	router.GET("/health", func(c *gin.Context) {
		leaderMutex.RLock()
		status := "UP"
		if !isLeader {
			status = "UP (follower)"
		}
		role := getRole()
		leaderMutex.RUnlock()

		// 获取Pod名称
		podName := os.Getenv("POD_NAME")
		if podName == "" {
			podName, _ = os.Hostname()
		}

		c.JSON(http.StatusOK, gin.H{
			"status":   status,
			"role":     role,
			"pod_name": podName,
		})
	})

	router.GET("/ready", func(c *gin.Context) {
		if db == nil || gormDB == nil {
			fmt.Println("❌ Rdatabase not connected properly")
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "error",
				"reason": "database not connected properly",
			})
			return
		}
		if err := gormDB.Exec("SELECT 1").Error; err != nil {
			fmt.Printf("❌ Readiness check failed: database unreachable: %v\n", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "error",
				"reason": "database unreachable",
			})
			return
		}
		// 获取 Pod 名称
		podName := os.Getenv("POD_NAME")
		if podName == "" {
			podName, _ = os.Hostname()
		}

		c.JSON(http.StatusOK, gin.H{
			"status":   "ready",
			"pod_name": podName,
			"role":     getRole(),
		})
	})

	// 所有实例都注册读接口
	api := router.Group("/api/orders")
	{
		api.GET("", listOrders)
		api.GET("/:id", getOrder)
		api.POST("", leaderOnly(), createOrder)
		api.PUT("/:id", leaderOnly(), updateOrder)
		api.DELETE("/:id", leaderOnly(), deleteOrder)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-c
		fmt.Printf("🛑 收到退出信号: %v，正在释放 Leader 锁...", sig)
		cancel() // 触发 ReleaseOnCancel
	}()

	// 检查是否启用领导选举
	if os.Getenv("ENABLE_LEADER_ELECTION") == "true" {
		fmt.Println("🗳️  已启用领导选举功能")
		go startLeaderElection(ctx)
	} else {
		fmt.Println("ℹ️  未启用领导选举功能，默认为主节点")
		// 未启用选举时，默认作为主节点
		leaderMutex.Lock()
		isLeader = true
		leaderMutex.Unlock()
	}

	// 使用可关闭的 HTTP Server
	srv := http.Server{
		Addr:    ":8080",
		Handler: router,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("HTTP 服务器启动失败：%v", err)
		}
	}()

	fmt.Println("✅ HTTP 服务已启动，监听端口 :8080")

	// 等待退出信号
	<-ctx.Done()

	// 创建一个 5 秒超时的 context 用于优雅关闭
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel() // 确保释放资源

	fmt.Println("🛑 正在关闭 HTTP 服务...")
	if err := srv.Shutdown(shutdownCtx); err != nil {
		fmt.Printf("❌ HTTP 服务关闭失败: %v\n", err)
	} else {
		fmt.Println("✅ HTTP 服务已关闭")
	}
}

func leaderOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		leaderMutex.RLock()
		is := isLeader
		leaderMutex.RUnlock()
		if !is {
			c.JSON(http.StatusForbidden, gin.H{"error": "not the leader, write denied"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// 获取当前角色
func getRole() string {
	leaderMutex.RLock()
	defer leaderMutex.RUnlock()
	if isLeader {
		return "primary"
	}
	return "slave"
}

// 开始 Leader Election
// startLeaderElection 初始化并启动 Kubernetes 领导选举机制
// 参数 ctx 是 main 函数传过来的上下文，用于触发 ReleaseOnCancel 机制
// 执行步骤：
// 1. 获取 Kubernetes API 配置（优先集群内配置，失败则使用本地 kubeconfig）
// 2. 创建 Kubernetes 客户端集
// 3. 获取当前 Pod 的命名空间
// 4. 获取当前实例的唯一标识（用于领导选举）
// 5. 创建 Lease 资源锁（分布式锁机制）
// 6. 配置领导选举参数（租约有效期、续约时间、重试周期等）
// 7. 定义领导选举回调函数（成为领导者、失去领导者、检测到新领导者）
// 8. 启动领导选举进程
func startLeaderElection(ctx context.Context) {
	var config *rest.Config // Kubernetes API 配置
	var err error

	// 1. 尝试使用集群内配置（Service Account 方式）
	// InClusterConfig
	// 当程序运行在 Kubernetes Pod 内部 时使用，
	// 自动读取 /var/run/secrets/kubernetes.io/serviceaccount/ 下的 token 和 CA 证书。
	// /var/run/secrets/kubernetes.io/serviceaccount/
	// ├── ca.crt          # Kubernetes 集群的 CA 证书，用于 TSL 验证 API Server 的身份
	// ├── namespace       # 当前 Pod 所在的命名空间（Namespace）
	// └── token           # 当前 Pod 绑定的 ServiceAccount 的 JWT 令牌（用于身份认证）
	// 使用当前 Pod 的 ServiceAccount 身份访问 API Server。
	config, err = rest.InClusterConfig()
	if err != nil {
		// 2. 集群内配置失败，使用本地 kubeconfig 文件（适用于开发环境）
		// 从 HOME 环境变量获取用户目录，拼接 kubeconfig 文件路径
		home := os.Getenv("HOME")
		kubeconfig := home + "/.kube/config"
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		// masterUrl	string	（可选）API Server 的地址，例如：https://192.168.1.100:6443
		// 如果为空字符串 ""，则使用 kubeconfig 中的配置
		// kubeconfigPath	string	（可选）本地 kubeconfig 文件路径，例如：/home/user/.kube/config
		// 如果为空字符串，则使用默认路径（通常是 $HOME/.kube/config）
		if err != nil {
			// 配置获取失败，程序无法继续运行，直接 panic
			panic(err)
		}
	}

	// 3. 创建 Kubernetes 客户端集
	// clientset 提供了访问 Kubernetes API 的各种客户端
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		panic(err)
	}

	// 4. 获取当前 Pod 的命名空间
	// 优先从环境变量 POD_NAMESPACE 获取，默认为 default
	namespace := os.Getenv("POD_NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}

	// 5. 获取当前实例的唯一标识（用于领导选举）
	// 先尝试获取主机名，失败则使用 localhost
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "localhost"
	}
	// 优先从环境变量 POD_NAME 获取，为空则使用主机名作为标识
	podName := os.Getenv("POD_NAME")
	if podName == "" {
		podName = hostname
	}

	// 6. 创建 Lease 资源锁
	// Lease 是 Kubernetes 提供的一种分布式锁机制，适用于领导选举场景
	lock := &resourcelock.LeaseLock{
		LeaseMeta: metav1.ObjectMeta{
			Name:      "order-service-leader-lock", // Lease 资源名称
			Namespace: namespace,                   // Lease 资源所在命名空间
		},
		Client: clientset.CoordinationV1(), // 使用 CoordinationV1 API 客户端
		LockConfig: resourcelock.ResourceLockConfig{
			Identity: podName, // 当前实例的唯一标识
		},
	}

	// 7. 配置领导选举参数
	lec := leaderelection.LeaderElectionConfig{
		Lock:            lock,             // 使用上述创建的 Lease 锁
		LeaseDuration:   15 * time.Second, // 租约有效期，领导者需在此时间内续约
		RenewDeadline:   10 * time.Second, // 续约截止时间，当前 Leader 必须在此时间内成功续约，否则被视为失联
		RetryPeriod:     2 * time.Second,  // 重试周期，用于获取锁和续约的间隔，非主pod也会轮询地尝试获取锁资源
		ReleaseOnCancel: true,             // 是否在取消上下文时主动释放锁（false 更安全）;在生产环境中，我们希望快速切换 Leader，避免写服务长时间不可用，此时选择true。
		Callbacks: leaderelection.LeaderCallbacks{
			// 8. 成为领导者时的回调函数
			OnStartedLeading: func(ctx context.Context) {
				// 设置当前实例为主节点角色（使用互斥锁保证并发安全）
				leaderMutex.Lock()
				isLeader = true
				leaderMutex.Unlock()

				// 打印日志，表明已成为主节点
				fmt.Printf("🎉 Pod %s 已成为主节点\n", podName)

				// 阻塞当前协程，标志着‘领导任期’的开始，并一直持续到该任期结束（失去领导权）
				// 当租约丢失或程序关闭时，上下文会被取消
				<-ctx.Done()
			},
			// 9. 不再是领导者时的回调函数
			OnStoppedLeading: func() {
				// 更新角色为从节点
				leaderMutex.Lock()
				isLeader = false
				leaderMutex.Unlock()

				// 打印日志，表明已不再是主节点
				fmt.Printf("💔 Pod %s 不再是主节点\n", podName)
			},
			// 10. 检测到新领导者时的回调函数
			OnNewLeader: func(identity string) {
				// 仅在新领导者不是当前实例时打印日志
				if identity != podName {
					fmt.Printf("📢 新主节点: %s\n", identity)
				}
			},
		},
	}

	// 11. 启动领导选举进程
	// RunOrDie 会阻塞执行，直到领导选举结束或发生错误
	// 如果当前实例成为领导者后租约丢失，函数会自动退出
	// leaderelection.RunOrDie(context.TODO(), lec)
	// func RunOrDie(ctx context.Context, lec LeaderElectionConfig) {
	// 	le, err := NewLeaderElector(lec)
	// 	if err != nil {
	// 		panic(err)
	// 	}
	// 	if lec.WatchDog != nil {
	// 			lec.WatchDog.SetLeaderElection(le)
	// 		}
	// 		le.Run(ctx)
	// 	}
	// }
	/* 作用：启动领导选举主循环。
	行为：
		阻塞执行
		自动尝试获取锁
		成为 Leader 后运行 OnStartedLeading
		失去 Leader 后调用 OnStoppedLeading
	RunOrDie：如果发生不可恢复错误（如权限不足），会直接 panic
	替代方案：使用 Run(ctx, lec) 可自定义错误处理
	🛑 一旦调用此函数，除非上下文取消或 panic，否则不会返回 */
	// ✅ 新方式：使用 NewLeaderElector 创建可控制的选举器
	leaderElector, err := leaderelection.NewLeaderElector(lec)
	if err != nil {
		fmt.Printf("❌ 创建 LeaderElector 失败: %v\n", err)
		// 不 panic
		return
	}

	// ✅ 使用 Run 方法，可捕获错误，避免 panic
	fmt.Println("🗳️  开始领导选举...")
	leaderElector.Run(ctx)

	// 当 ctx 被 cancel，Run 会退出
	fmt.Println("🔚 领导选举已退出")
}

// 创建订单
func createOrder(c *gin.Context) {
	var order Order
	if err := c.ShouldBindJSON(&order); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 设置字段
	order.ID = generateID() // 注意：这里是 int64，不是 string
	order.Status = "pending"
	order.CreatedAt = time.Now()

	// 使用 GORM 插入
	if err := gormDB.Create(&order).Error; err != nil {
		fmt.Printf("❌ 创建订单失败: %v\n", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "数据库错误"})
		return
	}
	c.JSON(http.StatusCreated, order)
}

// 获取所有订单
func listOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "100"))

	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	} else if size > 200 {
		size = 200
	}

	var total int64
	if err := gormDB.Model(&Order{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询总数失败"})
		return
	}

	pages := (int(total) + size - 1) / size
	if page > pages && total > 0 {
		page = pages
	}

	var orders []Order
	offset := (page - 1) * size
	err := gormDB.Model(&Order{}).
		Order("created_at DESC, id DESC").
		Limit(size).
		Offset(offset).
		Find(&orders).Error
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询数据失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  orders,
		"total": total,
		"page":  page,
		"size":  len(orders),
		"pages": pages,
	})
}

func getOrder(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "无效的订单ID，必须为64位整数",
		})
		return
	}

	var order Order
	if err := gormDB.First(&order, "id = ?", id).Error; err != nil {
		fmt.Printf("❌ 查询订单失败 (ID: %d): %v\n", id, err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		}
		return
	}

	c.JSON(http.StatusOK, order)
}

func updateOrder(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "无效的订单ID，必须为64位整数",
		})
		return
	}

	var order Order
	if err := gormDB.First(&order, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		}
		return
	}

	var updatedData Order
	if err := c.ShouldBindJSON(&updatedData); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 构建更新字段
	updates := map[string]interface{}{
		"product_id": updatedData.ProductID,
		"quantity":   updatedData.Quantity,
		"amount":     updatedData.Amount,
		"status":     updatedData.Status,
	}

	if err := gormDB.Model(&order).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "数据库更新失败"})
		return
	}

	// 获取最新数据返回
	if err := gormDB.First(&order, "id = ?", id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法获取更新后的订单"})
		return
	}

	c.JSON(http.StatusOK, order) // 直接返回查询结果即可
}

func deleteOrder(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "无效的订单ID，必须为64位整数",
		})
		return
	}

	result := gormDB.Delete(&Order{}, "id = ?", id)

	if result.Error != nil {
		// 数据库层面出错（如连接失败、语法错误等）
		fmt.Printf("❌ 删除订单失败 (ID: %d): %v\n", id, result.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "数据库错误"})
		return
	}

	if result.RowsAffected == 0 {
		// 没有匹配的记录被删除
		c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		return
	}

	// 删除成功
	c.JSON(http.StatusOK, gin.H{"message": "Order deleted"})
}
