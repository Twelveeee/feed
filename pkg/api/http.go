package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Twelveeee/golib/constant"
	"github.com/Twelveeee/self-feed/pkg/script"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HTTPServer HTTP API服务器
type HTTPServer struct {
	engine    *gin.Engine
	port      int
	scheduler *script.Scheduler
}

// NewHTTPServer 创建HTTP服务器
func NewHTTPServer(port int, scheduler *script.Scheduler) *HTTPServer {
	gin.SetMode(gin.ReleaseMode)

	// 使用 gin.New() 而不是 gin.Default()，手动添加中间件
	engine := gin.New()

	server := &HTTPServer{
		engine:    engine,
		port:      port,
		scheduler: scheduler,
	}

	// 添加全局中间件
	engine.Use(TraceIDMiddleware())
	engine.Use(SlogMiddleware()) // 使用 slog 记录请求日志
	engine.Use(gin.Recovery())   // 添加 panic 恢复中间件

	server.setupRoutes()
	return server
}

// TraceIDMiddleware 为每个请求生成 trace_id 并添加到 context
func TraceIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 尝试从请求头获取 trace_id，如果没有则生成新的
		traceID := c.GetHeader("X-Trace-ID")
		if traceID == "" {
			traceID = uuid.New().String()
		}

		// 添加到 gin context
		c.Set("trace_id", traceID)

		// 添加到 request context（用于 slog）
		ctx := context.WithValue(c.Request.Context(), constant.TraceIDKey, traceID)
		c.Request = c.Request.WithContext(ctx)

		// 添加到响应头
		c.Header("X-Trace-ID", traceID)

		c.Next()
	}
}

// SlogMiddleware 使用 slog 记录请求日志的中间件
func SlogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		// 处理请求
		c.Next()

		// 计算耗时
		latency := time.Since(start)
		statusCode := c.Writer.Status()
		clientIP := c.ClientIP()

		// 使用 slog 记录请求日志
		slog.InfoContext(
			c.Request.Context(),
			"HTTP request",
			"method", method,
			"path", path,
			"status", statusCode,
			"latency", latency.String(),
			"client_ip", clientIP,
		)
	}
}

// BindRequest 根据请求方法自动选择参数绑定方式
// POST/PUT/PATCH: 从 JSON body 绑定
// GET/DELETE: 从 query 参数绑定
func BindRequest(c *gin.Context, req interface{}) error {
	method := c.Request.Method

	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		// POST/PUT/PATCH 请求：从 JSON body 读取
		return c.ShouldBindJSON(req)
	case http.MethodGet, http.MethodDelete:
		// GET/DELETE 请求：从 query 参数读取
		return c.ShouldBindQuery(req)
	default:
		// 其他方法默认尝试 JSON
		return c.ShouldBindJSON(req)
	}
}

// Start 启动HTTP服务器
func (s *HTTPServer) Start() error {
	addr := fmt.Sprintf(":%d", s.port)
	return s.engine.Run(addr)
}

// setupRoutes 设置路由
func (s *HTTPServer) setupRoutes() {
	apiGroup := s.engine.Group("/api")
	{
		// 订阅源相关
		apiGroup.POST("/sources/add", s.handleAddFeedSource)
		apiGroup.GET("/sources/list", s.handleListFeedSources)
		apiGroup.GET("/sources/options", s.handleGetFeedSourceOptions)

		// 文章相关 - 同时支持 GET 和 POST
		apiGroup.POST("/feeds/query", s.handleQueryFeeds)
		apiGroup.GET("/feeds/query", s.handleQueryFeeds)
	}

	// 健康检查
	s.engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, SuccessResponse(gin.H{"status": "ok"}))
	})
}

// handleAddFeedSource 处理添加订阅源请求
func (s *HTTPServer) handleAddFeedSource(c *gin.Context) {
	var req AddFeedSourceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusOK, BadRequestResponse(err.Error()))
		return
	}

	resp, err := AddFeedSource(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusOK, InternalErrorResponse(err.Error()))
		return
	}

	// 触发 scheduler 重新加载
	if s.scheduler != nil {
		s.scheduler.ReloadConfig(c.Request.Context())
	}

	c.JSON(http.StatusOK, SuccessResponse(resp))
}

// handleListFeedSources 处理列出订阅源请求
func (s *HTTPServer) handleListFeedSources(c *gin.Context) {
	var req ListFeedSourcesRequest

	// 使用通用绑定函数，自动从 query 参数绑定
	if err := BindRequest(c, &req); err != nil {
		c.JSON(http.StatusOK, BadRequestResponse(err.Error()))
		return
	}

	resp, err := ListFeedSources(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusOK, InternalErrorResponse(err.Error()))
		return
	}

	c.JSON(http.StatusOK, SuccessResponse(resp))
}

// handleGetFeedSourceOptions 处理获取订阅源选项请求
func (s *HTTPServer) handleGetFeedSourceOptions(c *gin.Context) {
	resp, err := GetFeedSourceOptions(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusOK, InternalErrorResponse(err.Error()))
		return
	}

	c.JSON(http.StatusOK, SuccessResponse(resp))
}

// handleQueryFeeds 处理查询文章请求（支持 GET 和 POST）
func (s *HTTPServer) handleQueryFeeds(c *gin.Context) {
	var req QueryFeedsRequest

	// 使用通用绑定函数，自动根据请求方法选择参数来源
	if err := BindRequest(c, &req); err != nil {
		c.JSON(http.StatusOK, BadRequestResponse(err.Error()))
		return
	}

	// 设置默认值
	if req.Limit <= 0 {
		req.Limit = 10
	}
	if req.Limit > 100 {
		req.Limit = 100
	}

	if req.StartAt == nil {
		startAt := time.Now().AddDate(0, 0, -7)
		req.StartAt = &startAt
	}

	resp, err := QueryFeeds(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusOK, InternalErrorResponse(err.Error()))
		return
	}

	c.JSON(http.StatusOK, SuccessResponse(resp))
}
