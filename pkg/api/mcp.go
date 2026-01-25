package api

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// MCPServer MCP协议服务器
type MCPServer struct {
	server *mcpserver.SSEServer
	port   int
}

// NewMCPServer 创建MCP服务器
func NewMCPServer(port int) *MCPServer {
	// 创建MCP服务器
	handler := mcpserver.NewMCPServer("self-feed", "1.0.0")

	s := &MCPServer{
		port: port,
	}

	// 注册工具
	s.registerTools(handler)

	// 创建SSE服务器
	s.server = mcpserver.NewSSEServer(
		handler,
		mcpserver.WithBaseURL(fmt.Sprintf("http://localhost:%d", port)),
	)

	return s
}

// registerTools 注册MCP工具
func (s *MCPServer) registerTools(h *mcpserver.MCPServer) {
	// 添加订阅源
	h.AddTool(mcp.NewTool("add_feed_source",
		mcp.WithDescription("Add a new RSS feed source"),
		mcp.WithString("name",
			mcp.Required(),
			mcp.Description("The name of the feed source"),
		),
		mcp.WithString("url",
			mcp.Required(),
			mcp.Description("The RSS feed URL"),
		),
		mcp.WithNumber("interval",
			mcp.Description("Fetch interval in seconds (0 for default)"),
		),
		mcp.WithBoolean("enabled",
			mcp.Description("Whether the source is enabled"),
		),
	), mcpserver.ToolHandlerFunc(s.handleAddFeedSource))

	// 列出订阅源
	h.AddTool(mcp.NewTool("list_feed_sources",
		mcp.WithDescription("List all RSS feed sources"),
		mcp.WithBoolean("enabled",
			mcp.Description("Filter by enabled status"),
		),
	), mcpserver.ToolHandlerFunc(s.handleListFeedSources))

	// 查询文章
	h.AddTool(mcp.NewTool("query_feeds",
		mcp.WithDescription("Query feeds with filters"),
		mcp.WithNumber("source_id",
			mcp.Description("Filter by source ID"),
		),
		mcp.WithNumber("min_score",
			mcp.Description("Minimum score filter"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum number of results (default: 10, max: 100)"),
		),
		mcp.WithNumber("offset",
			mcp.Description("Offset for pagination"),
		),
	), mcpserver.ToolHandlerFunc(s.handleQueryFeeds))
}

// handleAddFeedSource 处理添加订阅源
func (s *MCPServer) handleAddFeedSource(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name := req.GetString("name", "")
	url := req.GetString("url", "")
	interval := req.GetInt("interval", 0)
	enabled := req.GetBool("enabled", true)

	if name == "" || url == "" {
		return s.errorResult("name and url are required"), nil
	}

	apiReq := &AddFeedSourceRequest{
		Name:     name,
		URL:      url,
		Interval: interval,
		Enabled:  enabled,
	}

	resp, err := AddFeedSource(ctx, apiReq)
	if err != nil {
		return s.errorResult(err.Error()), nil
	}

	result, _ := json.Marshal(resp)
	return s.successResult(string(result)), nil
}

// handleListFeedSources 处理列出订阅源
func (s *MCPServer) handleListFeedSources(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var enabled *bool
	args := req.GetArguments()
	if args != nil {
		if val, ok := args["enabled"].(bool); ok {
			enabled = &val
		}
	}

	apiReq := &ListFeedSourcesRequest{
		Enabled: enabled,
	}

	resp, err := ListFeedSources(ctx, apiReq)
	if err != nil {
		return s.errorResult(err.Error()), nil
	}

	result, _ := json.Marshal(resp)
	return s.successResult(string(result)), nil
}

// handleQueryFeeds 处理查询文章
func (s *MCPServer) handleQueryFeeds(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var sourceID *int64
	var minScore *int
	var categories []string
	var sources []string
	var cursor *string

	args := req.GetArguments()
	if args != nil {
		if val, ok := args["source_id"].(float64); ok {
			id := int64(val)
			sourceID = &id
		}
		if val, ok := args["min_score"].(float64); ok {
			score := int(val)
			minScore = &score
		}
		// 批量查询 categories
		if val, ok := args["categories"].([]interface{}); ok {
			for _, v := range val {
				if cat, ok := v.(string); ok {
					categories = append(categories, cat)
				}
			}
		}
		// 批量查询 sources
		if val, ok := args["sources"].([]interface{}); ok {
			for _, v := range val {
				if src, ok := v.(string); ok {
					sources = append(sources, src)
				}
			}
		}
		// 游标
		if val, ok := args["cursor"].(string); ok && val != "" {
			cursor = &val
		}
	}

	limit := req.GetInt("limit", 10)

	apiReq := &QueryFeedsRequest{
		SourceID:   sourceID,
		Categories: categories,
		Sources:    sources,
		MinScore:   minScore,
		Limit:      limit,
		Cursor:     cursor,
	}

	resp, err := QueryFeeds(ctx, apiReq)
	if err != nil {
		return s.errorResult(err.Error()), nil
	}

	result, _ := json.Marshal(resp)
	return s.successResult(string(result)), nil
}

// successResult 创建成功响应
func (s *MCPServer) successResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: text,
			},
		},
	}
}

// errorResult 创建错误响应
func (s *MCPServer) errorResult(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{
			mcp.TextContent{
				Type: "text",
				Text: message,
			},
		},
	}
}

// Start 启动MCP服务器
func (s *MCPServer) Start() error {
	addr := fmt.Sprintf(":%d", s.port)
	return s.server.Start(addr)
}

// Shutdown 关闭MCP服务器
func (s *MCPServer) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx)
}
