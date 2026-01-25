package model

import "time"

// FeedFilters 文章查询过滤器
type FeedFilters struct {
	SourceID   *int64     `json:"source_id,omitempty"`
	Categories []string   `json:"categories,omitempty"` // 支持批量查询
	Sources    []string   `json:"sources,omitempty"`    // 支持批量查询
	MinScore   *int       `json:"min_score,omitempty"`
	MaxScore   *int       `json:"max_score,omitempty"`
	StartTime  *time.Time `json:"start_time,omitempty"`
	EndTime    *time.Time `json:"end_time,omitempty"`
	Limit      int        `json:"limit"`
	// 游标分页（仅使用 ID）
	CursorID *int64 `json:"cursor_id,omitempty"` // 游标的 ID
}
