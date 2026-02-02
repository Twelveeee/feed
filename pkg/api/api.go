package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/Twelveeee/golib/utils"
	"github.com/Twelveeee/self-feed/pkg/model"
)

var (
	// optionsCache 用于缓存 Category 和 Source 选项，缓存时间 5 分钟
	optionsCache = utils.NewLocalCache(5 * time.Minute)
)

// AddFeedSourceRequest 添加订阅源请求
type AddFeedSourceRequest struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Source   string `json:"source"`
	URL      string `json:"url"`
	Interval int    `json:"interval"` // 抓取间隔(秒)，0表示使用默认值
	Enabled  bool   `json:"enabled"`
}

// AddFeedSourceResponse 添加订阅源响应
type AddFeedSourceResponse struct {
	ID int64 `json:"id"`
}

// AddFeedSource 添加订阅源
func AddFeedSource(ctx context.Context, req *AddFeedSourceRequest) (*AddFeedSourceResponse, error) {
	slog.InfoContext(ctx, "Adding feed source", "name", req.Name, "url", req.URL)

	// 自动判断 URLType 和 Source
	// 如果 URL 以 http:// 或 https:// 开头，则为普通 URL (type 0)
	// 否则为 RSSHub 路由 (type 1)
	urlType := model.UrlTypeRssRoute
	source := req.Source

	if strings.HasPrefix(req.URL, "http://") || strings.HasPrefix(req.URL, "https://") {
		urlType = model.UrlTypeHttpUrl
		// URL type = 0，取域名作为 source（如果用户未指定）
		if source == "" {
			if parsedURL, err := url.Parse(req.URL); err == nil {
				source = parsedURL.Host
			}
		}
	} else {
		// URL type = 1，取第一个字段作为 source（如果用户未指定）
		if source == "" {
			parts := strings.Split(strings.TrimPrefix(req.URL, "/"), "/")
			if len(parts) > 0 && parts[0] != "" {
				source = parts[0]
			}
		}
	}

	slog.InfoContext(ctx, "Feed source details",
		"url_type", urlType,
		"source", source,
		"category", req.Category)

	feedSource := &model.FeedSource{
		Name:     req.Name,
		Category: req.Category,
		Source:   source,
		URL:      req.URL,
		URLType:  urlType,
		Interval: req.Interval,
		Enabled:  req.Enabled,
	}

	if err := model.NewFeedSourceModel(ctx).Add(feedSource); err != nil {
		slog.ErrorContext(ctx, "Failed to add feed source", "error", err)
		return nil, err
	}

	// 清除缓存
	optionsCache.Clear()

	slog.InfoContext(ctx, "Feed source added successfully", "id", feedSource.ID)
	return &AddFeedSourceResponse{ID: feedSource.ID}, nil
}

// ListFeedSourcesRequest 列出订阅源请求
type ListFeedSourcesRequest struct {
	Enabled *bool `json:"enabled,omitempty" form:"enabled"`
}

// ListFeedSourcesResponse 列出订阅源响应
type ListFeedSourcesResponse struct {
	Sources []*model.FeedSource `json:"sources"`
}

// ListFeedSources 列出订阅源
func ListFeedSources(ctx context.Context, req *ListFeedSourcesRequest) (*ListFeedSourcesResponse, error) {
	sources, err := model.NewFeedSourceModel(ctx).GetList(req.Enabled)
	if err != nil {
		return nil, err
	}

	return &ListFeedSourcesResponse{Sources: sources}, nil
}

// GetFeedSourceOptionsResponse 获取订阅源选项响应
type GetFeedSourceOptionsResponse struct {
	Categories []string `json:"categories"`
	Sources    []string `json:"sources"`
}

// GetFeedSourceOptions 获取订阅源选项（带缓存）
func GetFeedSourceOptions(ctx context.Context) (*GetFeedSourceOptionsResponse, error) {
	// 尝试从缓存获取
	data, hit, err := optionsCache.GetOrSet("feed_source_options", func() (interface{}, error) {
		sourceModel := model.NewFeedSourceModel(ctx)

		// 获取 categories 和 sources
		categories, err := sourceModel.GetDistinctCategories()
		if err != nil {
			return nil, err
		}

		sources, err := sourceModel.GetDistinctSources()
		if err != nil {
			return nil, err
		}

		return &GetFeedSourceOptionsResponse{
			Categories: categories,
			Sources:    sources,
		}, nil
	})

	if err != nil {
		return nil, err
	}

	// 类型断言
	resp := data.(*GetFeedSourceOptionsResponse)

	// 记录缓存命中情况（可选）
	_ = hit

	return resp, nil
}

// QueryFeedsRequest 查询文章请求
type QueryFeedsRequest struct {
	SourceID   *int64     `json:"source_id,omitempty" form:"source_id"`
	Categories []string   `json:"categories,omitempty" form:"categories"` // 支持批量查询
	Sources    []string   `json:"sources,omitempty" form:"sources"`       // 支持批量查询
	MinScore   *int       `json:"min_score,omitempty" form:"min_score"`
	MaxScore   *int       `json:"max_score,omitempty" form:"max_score"`
	StartAt    *time.Time `json:"start_at,omitempty" form:"start_at" time_format:"2006-01-02T15:04:05Z07:00"`
	EndAt      *time.Time `json:"end_at,omitempty" form:"end_at" time_format:"2006-01-02T15:04:05Z07:00"`
	Limit      int        `json:"limit" form:"limit"`
	Cursor     *string    `json:"cursor,omitempty" form:"cursor"` // 游标分页
}

// FeedResponse 文章响应（不包含 Content）
type FeedResponse struct {
	ID             int64      `json:"id"`
	SourceID       int64      `json:"source_id"`
	Title          string     `json:"title"`
	Link           string     `json:"link"`
	PubTime        *time.Time `json:"pub_time,omitempty"`
	GeneratedTitle *string    `json:"generated_title,omitempty"`
	Score          *int       `json:"score,omitempty"`
	Summary        *string    `json:"summary,omitempty"`
	SummaryHtml    *string    `json:"summary_html,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	Source         *struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Category string `json:"category"`
		Source   string `json:"source"`
	} `json:"source,omitempty"`
}

// QueryFeedsResponse 查询文章响应
type QueryFeedsResponse struct {
	Feeds      []*FeedResponse `json:"feeds"`
	HasMore    bool            `json:"has_more"`              // 是否还有更多数据
	NextCursor *string         `json:"next_cursor,omitempty"` // 下一页游标
}

// QueryFeeds 查询文章
func QueryFeeds(ctx context.Context, req *QueryFeedsRequest) (*QueryFeedsResponse, error) {
	// 解析游标（如果提供）
	var cursor *FeedCursor
	var err error
	if req.Cursor != nil && *req.Cursor != "" {
		cursor, err = DecodeCursor(*req.Cursor)
		if err != nil {
			return nil, fmt.Errorf("invalid cursor: %w", err)
		}
	}

	// 构建过滤器
	filters := &model.FeedFilters{
		SourceID:   req.SourceID,
		Categories: req.Categories, // 批量查询
		Sources:    req.Sources,    // 批量查询
		MinScore:   req.MinScore,
		MaxScore:   req.MaxScore,
		StartTime:  req.StartAt,
		EndTime:    req.EndAt,
		Limit:      req.Limit,
	}

	// 如果使用游标分页，设置游标字段
	if cursor != nil {
		filters.CursorPubTime = cursor.PubTime
		filters.CursorID = cursor.ID
	}

	// 查询时多取一条，用于判断是否还有下一页
	originalLimit := filters.Limit
	if originalLimit > 0 {
		filters.Limit = originalLimit + 1
	}

	feeds, err := model.NewFeedModel(ctx).GetList(filters)
	if err != nil {
		return nil, err
	}

	// 判断是否还有更多数据
	hasMore := false
	var nextCursor *string
	if originalLimit > 0 && len(feeds) > originalLimit {
		hasMore = true
		feeds = feeds[:originalLimit] // 只返回请求的数量

		// 生成下一页游标（使用最后一条记录的 PubTime 和 ID）
		lastFeed := feeds[len(feeds)-1]
		nextCursorObj := &FeedCursor{
			PubTime: lastFeed.PubTime,
			ID:      lastFeed.ID,
		}
		encoded, err := EncodeCursor(nextCursorObj)
		if err != nil {
			slog.WarnContext(ctx, "Failed to encode next cursor", "error", err)
		} else {
			nextCursor = &encoded
		}
	}

	// 转换为响应格式（去除 Content 字段）
	feedResponses := make([]*FeedResponse, 0, len(feeds))
	for _, feed := range feeds {
		resp := &FeedResponse{
			ID:             feed.ID,
			SourceID:       feed.SourceID,
			Title:          feed.Title,
			Link:           feed.Link,
			PubTime:        feed.PubTime,
			GeneratedTitle: feed.GeneratedTitle,
			Score:          feed.Score,
			Summary:        feed.Summary,
			SummaryHtml:    feed.SummaryHtml,
			CreatedAt:      feed.CreatedAt,
		}

		// 如果有 Source 数据，转换为简化格式
		if feed.Source.ID != 0 {
			resp.Source = &struct {
				ID       int64  `json:"id"`
				Name     string `json:"name"`
				Category string `json:"category"`
				Source   string `json:"source"`
			}{
				ID:       feed.Source.ID,
				Name:     feed.Source.Name,
				Category: feed.Source.Category,
				Source:   feed.Source.Source,
			}
		}

		feedResponses = append(feedResponses, resp)
	}

	return &QueryFeedsResponse{
		Feeds:      feedResponses,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}
