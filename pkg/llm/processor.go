package llm

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/Twelveeee/golib/gtask"
	"github.com/Twelveeee/self-feed/pkg/config"
	"github.com/Twelveeee/self-feed/pkg/model"
)

// Processor 文章处理器
type Processor struct {
	cfg               *config.Config
	titleClient       *Client
	scoreClient       *Client
	summaryClient     *Client
	summaryHtmlClient *Client
}

// NewProcessor 创建文章处理器
func NewProcessor(cfg *config.Config) *Processor {
	// 根据配置选择不同的LLM
	titleLLM := cfg.GetLLM(cfg.Prompt.TitleLLM)
	scoreLLM := cfg.GetLLM(cfg.Prompt.ScoreLLM)
	summaryLLM := cfg.GetLLM(cfg.Prompt.SummaryLLM)
	summaryHtmlLLM := cfg.GetLLM(cfg.Prompt.SummaryHtmlLLM)

	// 使用全局管理器获取客户端，确保同一个LLM配置共享限速器
	manager := GetManager()

	return &Processor{
		cfg:               cfg,
		titleClient:       manager.GetClient(titleLLM),
		scoreClient:       manager.GetClient(scoreLLM),
		summaryClient:     manager.GetClient(summaryLLM),
		summaryHtmlClient: manager.GetClient(summaryHtmlLLM),
	}
}

// ProcessFeed 处理文章（生成标题、评分、总结）
// 使用 gtask 并发处理各个步骤，即使某些步骤失败也会继续处理其他步骤
func (p *Processor) ProcessFeed(ctx context.Context, feed *model.Feed, force bool) error {
	var mu sync.Mutex

	g := &gtask.Group{
		Concurrent:    4, // 最多4个任务并发
		AllowSomeFail: true,
	}

	// 1. 生成标题
	if force || feed.GeneratedTitle == nil {
		g.Go(func() error {
			title, err := p.GenerateTitle(ctx, feed.Title)
			if err != nil {
				return fmt.Errorf("failed to generate title: %w", err)
			}
			mu.Lock()
			feed.GeneratedTitle = title
			mu.Unlock()
			return nil
		})
	}

	// 2. 评分
	if force || feed.Score == nil {
		g.Go(func() error {
			score, err := p.ScoreArticle(ctx, feed.Content)
			if err != nil {
				return fmt.Errorf("failed to score article: %w", err)
			}
			mu.Lock()
			feed.Score = score
			mu.Unlock()
			return nil
		})
	}

	// 3. 生成总结
	if force || feed.Summary == nil {
		g.Go(func() error {
			summary, err := p.SummarizeArticle(ctx, feed.Content)
			if err != nil {
				return fmt.Errorf("failed to summarize article: %w", err)
			}
			mu.Lock()
			feed.Summary = summary
			mu.Unlock()
			return nil
		})
	}

	// 4. 生成总结 html
	if force || feed.SummaryHtml == nil {
		g.Go(func() error {
			summaryHtml, err := p.SummarizeArticleHTML(ctx, feed.Content)
			if err != nil {
				return fmt.Errorf("failed to summarize article html: %w", err)
			}
			mu.Lock()
			feed.SummaryHtml = summaryHtml
			mu.Unlock()
			return nil
		})
	}

	// 等待所有任务完成，gtask.Wait() 会返回汇总的错误信息
	_, err := g.Wait()
	return err
}

// GenerateTitle 生成标题
func (p *Processor) GenerateTitle(ctx context.Context, title string) (*string, error) {
	if p.cfg.Prompt.TitlePrompt == "" {
		return nil, nil
	}
	prompt := p.cfg.Prompt.TitlePrompt + "\n\n raw title:" + title
	generateTitle, err := p.titleClient.Complete(ctx, prompt)
	if err != nil {
		return nil, err
	}

	// 清理标题
	generateTitle = strings.Trim(generateTitle, `"'`)
	generateTitle = strings.TrimSpace(generateTitle)
	if generateTitle == "" {
		return nil, nil
	}

	return &generateTitle, nil
}

// ScoreArticle 文章评分
func (p *Processor) ScoreArticle(ctx context.Context, content string) (*int, error) {
	if p.cfg.Prompt.ScorePrompt == "" {
		return nil, nil
	}
	prompt := p.cfg.Prompt.ScorePrompt + "\n\n raw content:\n" + content
	scoreStr, err := p.scoreClient.Complete(ctx, prompt)
	if err != nil {
		return nil, err
	}

	// 解析评分
	scoreStr = strings.TrimSpace(scoreStr)
	score, err := strconv.Atoi(scoreStr)
	if err != nil {
		// 如果解析失败，尝试提取数字
		score = extractNumber(scoreStr)
		if score < 0 || score > 10 {
			return nil, fmt.Errorf("invalid score: %s", scoreStr)
		}
	}

	// 确保评分在0-10范围内
	if score < 0 {
		score = 0
	}
	if score > 10 {
		score = 10
	}

	return &score, nil
}

// SummarizeArticle 生成总结
func (p *Processor) SummarizeArticle(ctx context.Context, content string) (*string, error) {
	if p.cfg.Prompt.SummaryPrompt == "" {
		return nil, nil
	}
	prompt := p.cfg.Prompt.SummaryPrompt + "\n\n raw content:\n" + content
	summary, err := p.summaryClient.Complete(ctx, prompt)
	if err != nil {
		return nil, err
	}

	summary = strings.TrimSpace(summary)
	if summary == "" {
		return nil, nil
	}

	return &summary, nil
}

// SummarizeArticleHTML 生成HTML格式的总结
func (p *Processor) SummarizeArticleHTML(ctx context.Context, content string) (*string, error) {
	if p.cfg.Prompt.SummaryHtmlPrompt == "" {
		return nil, nil
	}
	prompt := p.cfg.Prompt.SummaryHtmlPrompt + "\n\n raw content:\n" + content
	summaryHtml, err := p.summaryHtmlClient.Complete(ctx, prompt)
	if err != nil {
		return nil, err
	}

	summaryHtml = strings.TrimSpace(summaryHtml)
	return &summaryHtml, nil
}

// extractNumber 从字符串中提取数字
func extractNumber(s string) int {
	var numStr string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			numStr += string(r)
		}
	}

	if numStr == "" {
		return -1
	}

	num, err := strconv.Atoi(numStr)
	if err != nil {
		return -1
	}

	return num
}
