package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Twelveeee/golib/logger"
	"github.com/Twelveeee/self-feed/pkg/api"
	"github.com/Twelveeee/self-feed/pkg/config"
	"github.com/Twelveeee/self-feed/pkg/database"
	"github.com/Twelveeee/self-feed/pkg/model"
	"github.com/Twelveeee/self-feed/pkg/script"
)

func main() {
	// 加载配置
	cfg, err := config.LoadConfig("config/config.yml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 创建上下文
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 初始化日志
	log, closeFunc, err := logger.NewLogger(ctx, &cfg.LogConfig)
	if err != nil {
		panic(err)
	}
	defer closeFunc()
	slog.SetDefault(log)

	slog.InfoContext(ctx, "Configuration loaded successfully")

	// 初始化数据库
	if err := database.InitDatabase(&cfg.Database); err != nil {
		panic(err)
	}

	defer database.Close()
	slog.InfoContext(ctx, "Database connected successfully")

	// 自动创建表
	if err := model.AutoMigrate(); err != nil {
		panic(err)
	}
	slog.InfoContext(ctx, "Database migrated successfully")

	// 创建 scheduler（但不立即启动）
	scheduler := script.NewScheduler(cfg)

	// 启动HTTP服务器
	go func() {
		httpServer := api.NewHTTPServer(cfg.API.HTTPPort, scheduler)
		slog.InfoContext(ctx, "Starting HTTP server", "port:", cfg.API.HTTPPort)
		if err := httpServer.Start(); err != nil {
			slog.ErrorContext(ctx, "HTTP server failed,", "err", err)
		}
	}()

	// 启动MCP服务器
	go func() {
		mcpServer := api.NewMCPServer(cfg.API.MCPPort)
		slog.InfoContext(ctx, "Starting MCP server", "port:", cfg.API.MCPPort)
		if err := mcpServer.Start(); err != nil {
			slog.ErrorContext(ctx, "MCP server failed,", "err", err)
		}
	}()

	// 根据配置决定是否启动定时抓取脚本
	if cfg.Script.IsEnabled() {
		// 异步启动定时抓取脚本（不阻塞服务启动）
		go func() {
			slog.InfoContext(ctx, "Starting scheduler...")
			if err := scheduler.Start(ctx); err != nil {
				slog.ErrorContext(ctx, "Scheduler failed to start", "error", err)
			}
		}()
		defer scheduler.Stop(ctx)
	} else {
		slog.InfoContext(ctx, "Scheduler is disabled by configuration")
	}

	slog.InfoContext(ctx, "All services started successfully")
	slog.InfoContext(ctx, "Self-Feed RSS system is running...")
	slog.InfoContext(ctx, fmt.Sprintf("HTTP API: http://localhost:%d", cfg.API.HTTPPort))
	slog.InfoContext(ctx, fmt.Sprintf("MCP Server: http://localhost:%d", cfg.API.MCPPort))

	// 等待中断信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	slog.InfoContext(ctx, "Shutting down gracefully...")
	cancel()
}
