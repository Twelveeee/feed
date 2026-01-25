package database

import (
	"fmt"
	"log/slog"

	"github.com/Twelveeee/golib/logger"
	"github.com/Twelveeee/self-feed/pkg/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var GormDB *gorm.DB

// 初始化
func InitDatabase(cfg *config.DatabaseConfig) error {
	// 先尝试创建数据库（如果不存在）
	if err := createDatabaseIfNotExists(cfg); err != nil {
		return fmt.Errorf("failed to create database: %w", err)
	}

	// 连接到目标数据库
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.DBName)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.NewGormAdapter(slog.Default()),
	})
	if err != nil {
		return fmt.Errorf("failed to connect database: %w", err)
	}
	GormDB = db
	return nil
}

// createDatabaseIfNotExists 如果数据库不存在则创建
func createDatabaseIfNotExists(cfg *config.DatabaseConfig) error {
	// 连接到 postgres 默认数据库
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=postgres sslmode=disable",
		cfg.Host, cfg.Port, cfg.User, cfg.Password)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.NewGormAdapter(slog.Default()),
	})
	if err != nil {
		return fmt.Errorf("failed to connect to postgres database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %w", err)
	}
	defer sqlDB.Close()

	// 检查数据库是否存在
	var exists bool
	query := fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = '%s')", cfg.DBName)
	if err := db.Raw(query).Scan(&exists).Error; err != nil {
		return fmt.Errorf("failed to check database existence: %w", err)
	}

	// 如果不存在则创建
	if !exists {
		createSQL := fmt.Sprintf("CREATE DATABASE %s", cfg.DBName)
		if err := db.Exec(createSQL).Error; err != nil {
			return fmt.Errorf("failed to create database: %w", err)
		}
		slog.Info("Database created successfully", "dbname", cfg.DBName)
	}

	return nil
}

func Close() error {
	if GormDB != nil {
		if sqlDB, err := GormDB.DB(); err == nil {
			if err := sqlDB.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}
