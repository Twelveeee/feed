package model

import (
	"context"
	"time"

	"github.com/Twelveeee/self-feed/pkg/database"
	"gorm.io/gorm"
)

// Feed 文章模型
type Feed struct {
	ID             int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	SourceID       int64          `gorm:"not null;index" json:"source_id"`
	Title          string         `gorm:"type:text;not null" json:"title"`
	Link           string         `gorm:"type:text;not null" json:"link"`
	Content        string         `gorm:"type:text" json:"content"`
	PubTime        *time.Time     `gorm:"index" json:"pub_time,omitempty"`
	GeneratedTitle *string        `gorm:"type:text" json:"generated_title,omitempty"`
	Score          *int           `gorm:"index" json:"score,omitempty"`
	Summary        *string        `gorm:"type:text" json:"summary,omitempty"`
	SummaryHtml    *string        `gorm:"type:text" json:"summary_html,omitempty"`
	CreatedAt      time.Time      `gorm:"autoCreateTime;index" json:"created_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`

	// 关联
	Source FeedSource `gorm:"foreignKey:SourceID" json:"source,omitempty"`
}

// TableName 指定表名
func (Feed) TableName() string {
	return "feeds"
}

type FeedModel struct {
	db *gorm.DB
}

func NewFeedModel(ctx context.Context) *FeedModel {
	return &FeedModel{db: database.GormDB.WithContext(ctx)}
}

func NewFeedModelWithDB(db *gorm.DB) *FeedModel {
	return &FeedModel{db: db}
}

// Add 添加文章（自动去重）
func (m *FeedModel) Add(feed *Feed) error {
	// 使用 FirstOrCreate 实现去重
	result := m.db.Where("source_id = ? AND link = ?", feed.SourceID, feed.Link).FirstOrCreate(feed)
	return result.Error
}

// GetList 查询文章列表
func (m *FeedModel) GetList(filters *FeedFilters) ([]*Feed, error) {
	var feeds []*Feed
	query := m.db.Preload("Source")

	// 应用过滤条件
	if filters.SourceID != nil {
		query = query.Where("feeds.source_id = ?", *filters.SourceID)
	}

	// 批量查询 Categories
	if len(filters.Categories) > 0 {
		query = query.Joins("JOIN feed_sources ON feed_sources.id = feeds.source_id").
			Where("feed_sources.category IN ?", filters.Categories)
	}

	// 批量查询 Sources
	if len(filters.Sources) > 0 {
		query = query.Joins("JOIN feed_sources ON feed_sources.id = feeds.source_id").
			Where("feed_sources.source IN ?", filters.Sources)
	}

	if filters.MinScore != nil {
		query = query.Where("feeds.score >= ?", *filters.MinScore)
	}
	if filters.MaxScore != nil {
		query = query.Where("feeds.score <= ?", *filters.MaxScore)
	}
	if filters.StartTime != nil {
		query = query.Where("feeds.pub_time >= ?", *filters.StartTime)
	}
	if filters.EndTime != nil {
		query = query.Where("feeds.pub_time <= ?", *filters.EndTime)
	}

	// 游标分页逻辑（使用 PubTime + ID 复合游标）
	if filters.CursorPubTime != nil {
		// 使用复合条件：(pub_time < cursor_pub_time) OR (pub_time = cursor_pub_time AND id < cursor_id)
		// 这样可以处理相同 pub_time 的情况，确保分页的准确性
		if filters.CursorID > 0 {
			query = query.Where(
				"(feeds.pub_time < ?) OR (feeds.pub_time = ? AND feeds.id < ?)",
				*filters.CursorPubTime,
				*filters.CursorPubTime,
				filters.CursorID,
			)
		} else {
			// 兼容旧版本：如果没有 CursorID，只使用 PubTime
			query = query.Where("feeds.pub_time < ?", *filters.CursorPubTime)
		}
	}

	// 排序：按 PubTime 降序，相同时间按 ID 降序（确保排序稳定）
	query = query.Order("feeds.pub_time DESC, feeds.id DESC")

	// 分页
	if filters.Limit > 0 {
		query = query.Limit(filters.Limit)
	}

	err := query.Find(&feeds).Error
	return feeds, err
}

// GetByID 根据ID获取文章
func (m *FeedModel) GetByID(id int64) (*Feed, error) {
	var feed Feed
	err := m.db.Preload("Source").First(&feed, id).Error
	if err != nil {
		return nil, err
	}
	return &feed, nil
}

// UpdateLLMResult 更新文章的LLM处理结果
func (m *FeedModel) UpdateLLMResult(id int64, score *int, generatedTitle, summary, summaryHtml *string) error {
	updates := make(map[string]interface{})

	if generatedTitle != nil {
		updates["generated_title"] = *generatedTitle
	}
	if score != nil {
		updates["score"] = *score
	}
	if summary != nil {
		updates["summary"] = *summary
	}
	if summaryHtml != nil {
		updates["summary_html"] = *summaryHtml
	}

	return m.db.Model(&Feed{}).
		Where("id = ?", id).
		Updates(updates).Error
}

// Exists 检查文章是否已存在
func (m *FeedModel) Exists(sourceID int64, link string) (bool, error) {
	var count int64
	err := m.db.Model(&Feed{}).
		Where("source_id = ? AND link = ?", sourceID, link).
		Count(&count).Error
	return count > 0, err
}

// GetExistingLinks 批量检查文章链接是否已存在，返回已存在的链接集合
func (m *FeedModel) GetExistingLinks(sourceID int64, links []string) (map[string]bool, error) {
	if len(links) == 0 {
		return make(map[string]bool), nil
	}

	var existingFeeds []Feed
	err := m.db.Model(&Feed{}).
		Unscoped(). // 查询包括软删除的记录
		Select("link").
		Where("source_id = ? AND link IN ?", sourceID, links).
		Find(&existingFeeds).Error
	if err != nil {
		return nil, err
	}

	// 构建已存在链接的集合
	existingLinks := make(map[string]bool, len(existingFeeds))
	for _, feed := range existingFeeds {
		existingLinks[feed.Link] = true
	}

	return existingLinks, nil
}

// GetIncompleteLLMFeeds 获取未完成 LLM 处理的文章
func (m *FeedModel) GetIncompleteLLMFeeds(limit int) ([]*Feed, error) {
	var feeds []*Feed
	query := m.db.Where("generated_title IS NULL OR summary IS NULL OR summary_html IS NULL OR score IS NULL")

	if limit > 0 {
		query = query.Limit(limit)
	}

	// 按创建时间排序，优先处理较早的文章
	query = query.Order("created_at ASC")

	err := query.Find(&feeds).Error
	return feeds, err
}

// SoftDelete 软删除文章（标记为已删除）
func (m *FeedModel) SoftDelete(feedID int64) error {
	return m.db.Delete(&Feed{}, feedID).Error
}
