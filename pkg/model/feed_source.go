package model

import (
	"context"
	"time"

	"github.com/Twelveeee/self-feed/pkg/database"
	"gorm.io/gorm"
)

const (
	UrlTypeHttpUrl  = 0 // 普通的url
	UrlTypeRssRoute = 1 // RSSHub的路由
)

// FeedSource 订阅源模型
type FeedSource struct {
	ID          int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string         `gorm:"type:varchar(255);not null" json:"name"`
	Category    string         `gorm:"type:varchar(255)" json:"category"` // 分类
	Source      string         `gorm:"type:varchar(255)" json:"source"`   // 来源
	URL         string         `gorm:"type:text;not null;uniqueIndex" json:"url"`
	URLType     int            `gorm:"type:int;default:0" json:"url_type"` // 0: URL, 1: RSS_HUB
	Interval    int            `gorm:"default:0" json:"interval"`          // 抓取间隔(秒)，0表示使用默认值
	Enabled     bool           `gorm:"default:true" json:"enabled"`
	CreatedAt   time.Time      `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time      `gorm:"autoUpdateTime" json:"updated_at"`
	LastFetchAt *time.Time     `json:"last_fetch_at,omitempty"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName 指定表名
func (FeedSource) TableName() string {
	return "feed_sources"
}

type FeedSourceModel struct {
	db *gorm.DB
}

func NewFeedSourceModel(ctx context.Context) *FeedSourceModel {
	return &FeedSourceModel{db: database.GormDB.WithContext(ctx)}
}

func NewFeedSourceModelWithDB(db *gorm.DB) *FeedSourceModel {
	return &FeedSourceModel{db: db}
}

// Add 添加订阅源
func (m *FeedSourceModel) Add(source *FeedSource) error {
	return m.db.Create(source).Error
}

// GetList 获取订阅源列表
func (m *FeedSourceModel) GetList(enabled *bool) ([]*FeedSource, error) {
	var sources []*FeedSource
	query := m.db

	if enabled != nil {
		query = query.Where("enabled = ?", *enabled)
	}

	err := query.Find(&sources).Error
	return sources, err
}

// GetByID 根据ID获取订阅源
func (m *FeedSourceModel) GetByID(id int64) (*FeedSource, error) {
	var source FeedSource
	err := m.db.First(&source, id).Error
	if err != nil {
		return nil, err
	}
	return &source, nil
}

// Update 更新订阅源
func (m *FeedSourceModel) Update(source *FeedSource) error {
	return m.db.Save(source).Error
}

// UpdateLastFetch 更新订阅源最后抓取时间
func (m *FeedSourceModel) UpdateLastFetch(id int64) error {
	now := time.Now()
	return m.db.Model(&FeedSource{}).
		Where("id = ?", id).
		Update("last_fetch_at", now).Error
}

// Delete 删除订阅源（软删除）
func (m *FeedSourceModel) Delete(id int64) error {
	return m.db.Delete(&FeedSource{}, id).Error
}

// GetDistinctCategories 获取所有不重复的 Category
func (m *FeedSourceModel) GetDistinctCategories() ([]string, error) {
	var categories []string
	err := m.db.Model(&FeedSource{}).
		Distinct("category").
		Where("category != ''").
		Order("category ASC").
		Pluck("category", &categories).Error
	return categories, err
}

// GetDistinctSources 获取所有不重复的 Source
func (m *FeedSourceModel) GetDistinctSources() ([]string, error) {
	var sources []string
	err := m.db.Model(&FeedSource{}).
		Distinct("source").
		Where("source != ''").
		Order("source ASC").
		Pluck("source", &sources).Error
	return sources, err
}
