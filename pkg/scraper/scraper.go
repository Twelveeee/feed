package scraper

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Twelveeee/self-feed/pkg/model"
	"github.com/mmcdole/gofeed"
)

// Scraper RSS抓取器
type Scraper struct {
	parser          *gofeed.Parser
	rsshubEndpoint  string
	rsshubAccessKey string
}

// New 创建RSS抓取器
func NewScraper(rsshubEndpoint, rsshubAccessKey string) *Scraper {
	return &Scraper{
		parser:          gofeed.NewParser(),
		rsshubEndpoint:  rsshubEndpoint,
		rsshubAccessKey: rsshubAccessKey,
	}
}

// FetchFeed 抓取RSS订阅源
func (s *Scraper) FetchFeed(ctx context.Context, source *model.FeedSource) ([]*model.Feed, error) {
	// 根据 URLType 构建实际的 URL
	feedURL, err := s.buildFeedURL(source)
	if err != nil {
		return nil, fmt.Errorf("failed to build feed URL: %w", err)
	}

	// 解析RSS
	feed, err := s.parser.ParseURLWithContext(feedURL, ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to parse RSS feed: %w", err)
	}

	// 转换为Feed模型
	feeds := make([]*model.Feed, 0, len(feed.Items))
	for _, item := range feed.Items {
		f := &model.Feed{
			SourceID: source.ID,
			Title:    item.Title,
			Link:     item.Link,
			Content:  s.extractContent(item),
			PubTime:  s.extractPubTime(item),
		}
		feeds = append(feeds, f)
	}

	return feeds, nil
}

// buildFeedURL 根据订阅源类型构建实际的 URL
func (s *Scraper) buildFeedURL(source *model.FeedSource) (string, error) {
	switch source.URLType {
	case model.UrlTypeHttpUrl:
		// 普通 HTTP URL，直接使用
		return source.URL, nil

	case model.UrlTypeRssRoute:
		// RSSHub 路由，需要拼接 endpoint
		if s.rsshubEndpoint == "" {
			return "", fmt.Errorf("RSSHub endpoint not configured, but source uses RSSHub route")
		}

		// 构建完整的 RSSHub URL
		endpoint := strings.TrimSuffix(s.rsshubEndpoint, "/")
		route := strings.TrimPrefix(source.URL, "/")
		url := endpoint + "/" + route

		// 如果配置了 access key，添加到 URL
		if s.rsshubAccessKey != "" && !strings.Contains(url, "key=") {
			if strings.Contains(url, "?") {
				url += "&key=" + s.rsshubAccessKey
			} else {
				url += "?key=" + s.rsshubAccessKey
			}
		}

		return url, nil

	default:
		return "", fmt.Errorf("unknown URL type: %d", source.URLType)
	}
}

// extractContent 提取文章内容
func (s *Scraper) extractContent(item *gofeed.Item) string {
	// 优先使用Content，其次使用Description
	if item.Content != "" {
		return s.cleanHTML(item.Content)
	}
	if item.Description != "" {
		return s.cleanHTML(item.Description)
	}
	return ""
}

// extractPubTime 提取发布时间
func (s *Scraper) extractPubTime(item *gofeed.Item) *time.Time {
	if item.PublishedParsed != nil {
		return item.PublishedParsed
	}
	if item.UpdatedParsed != nil {
		return item.UpdatedParsed
	}
	now := time.Now()
	return &now
}

// cleanHTML 清理HTML标签（简单实现）
func (s *Scraper) cleanHTML(html string) string {
	// 移除常见的HTML标签
	replacements := []string{
		"<br>", "\n",
		"<br/>", "\n",
		"<br />", "\n",
		"<p>", "\n",
		"</p>", "\n",
		"<div>", "\n",
		"</div>", "\n",
	}

	content := html
	for i := 0; i < len(replacements); i += 2 {
		content = strings.ReplaceAll(content, replacements[i], replacements[i+1])
	}

	// 移除其他HTML标签（简单正则替换）
	// 注意：这是一个简化版本，生产环境建议使用专门的HTML清理库
	content = removeHTMLTags(content)

	// 清理多余的空白
	content = strings.TrimSpace(content)
	lines := strings.Split(content, "\n")
	var cleanedLines []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			cleanedLines = append(cleanedLines, line)
		}
	}

	return strings.Join(cleanedLines, "\n")
}

// removeHTMLTags 移除HTML标签（简单实现）
func removeHTMLTags(s string) string {
	var result strings.Builder
	inTag := false

	for _, r := range s {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			continue
		}
		if !inTag {
			result.WriteRune(r)
		}
	}

	return result.String()
}
