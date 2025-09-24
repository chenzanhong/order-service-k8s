package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	_ "github.com/lib/pq"     // PostgreSQL 驱动
	"gorm.io/driver/postgres" // GORM PostgreSQL 驱动
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	// db 是标准的 SQL 数据库连接（用于兼容现有代码）
	db *sql.DB
	// gormDB 是 GORM 的数据库连接实例
	gormDB *gorm.DB
)

// ConnDB 初始化数据库连接，包括标准 SQL 连接和 GORM 连接
func ConnDB() error {
	// 从环境变量中获取数据库配置
	user := os.Getenv("POSTGRES_USER")
	password := os.Getenv("POSTGRES_PASSWORD")
	host := os.Getenv("POSTGRES_HOST")
	port := os.Getenv("POSTGRES_PORT")
	dbname := os.Getenv("POSTGRES_DB")

	// 如果没有设置单个参数，尝试使用 DATABASE_URL 作为备选
	// databaseURL := os.Getenv("DATABASE_URL")

	// 验证必要的配置
	if user == "" || password == "" || host == "" || port == "" || dbname == "" {
		return errors.New("数据库连接配置不完整，请设置POSTGRES_USER/POSTGRES_PASSWORD/POSTGRES_HOST/POSTGRES_PORT/POSTGRES_DB环境变量")
	}

	// 构建连接字符串
	// var connStr string
	// if databaseURL != "" {
	// 	connStr = databaseURL
	// } else {
	connStr := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname)
	// }

	var err error
	// 1. 初始化标准 SQL 连接（为了兼容现有的 sql.DB 代码）
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		return fmt.Errorf("❌ 数据库连接失败: %w", err)
	}

	if err = db.Ping(); err != nil {
		return fmt.Errorf("❌ 数据库 Ping 失败: %w", err)
	}

	// 设置连接池配置
	db.SetMaxOpenConns(25)                 // 最大打开连接数
	db.SetMaxIdleConns(5)                  // 最大空闲连接数
	db.SetConnMaxLifetime(5 * time.Minute) // 连接最长存活时间

	// 2. 初始化 GORM DB 连接
	// 配置 GORM 日志级别（开发环境设为 Info，生产环境可设为 Warn）
	logLevel := logger.Info
	if os.Getenv("ENVIRONMENT") == "production" {
		logLevel = logger.Warn
	}

	gormDB, err = gorm.Open(postgres.New(postgres.Config{Conn: db}), &gorm.Config{
		Logger: logger.Default.LogMode(logLevel),
	})
	if err != nil {
		return fmt.Errorf("❌ GORM 初始化失败: %w", err)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return err
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	fmt.Println("✅ PostgreSQL 连接成功")
	fmt.Println("✅ GORM 初始化完成")
	return nil
}

func InitDB() error {
	// 3. 初始化数据库表结构（完全使用原生SQL）
	if err := initDB(); err != nil {
		return err
	}
	return nil
}

// initDB 初始化数据库表结构（完全使用原生SQL）
func initDB() error {
	if gormDB == nil {
		return errors.New("gorm.DB is nil")
	}

	// 直接使用SQL查询检查orders表是否存在
	tableExists := false
	result := gormDB.Raw(`
		SELECT EXISTS (
			SELECT 1 
			FROM information_schema.tables 
			WHERE table_schema = CURRENT_SCHEMA() 
			AND table_name = 'orders'
		)
	`).Scan(&tableExists)

	if result.Error != nil {
		return fmt.Errorf("❌ 检查orders表是否存在失败: %w", result.Error)
	}

	// 如果表不存在，则创建表
	if !tableExists {
		tx := gormDB.Exec(`
			CREATE TABLE orders (
				id BIGSERIAL PRIMARY KEY,
				product_id VARCHAR(50) NOT NULL,
				quantity INTEGER NOT NULL,
				amount DECIMAL(10,2) NOT NULL,
				status VARCHAR(20) NOT NULL DEFAULT 'pending',
				created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
			);
		`)

		if tx.Error != nil {
			return fmt.Errorf("❌ 创建orders表失败: %w", tx.Error)
		}

		fmt.Println("✅ orders表已成功创建")
	} else {
		fmt.Println("✅ orders表已存在")
	}

	// 为了兼容性，插入一条测试数据（如果表是空的）
	var count int64
	gormDB.Model(&Order{}).Count(&count)
	if count == 0 {
		testOrder := Order{
			ProductID: "test-product-001",
			Quantity:  1,
			Amount:    99.99,
			Status:    "pending",
			CreatedAt: time.Now(),
		}
		if err := gormDB.Create(&testOrder).Error;
			err != nil {
			fmt.Printf("⚠️ 插入测试数据失败: %v\n", err)
		} else {
			fmt.Println("✅ 已插入测试数据")
		}
	}

	return nil
}