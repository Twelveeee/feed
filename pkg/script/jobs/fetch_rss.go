package jobs

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Twelveeee/golib/gtask"
	"github.com/Twelveeee/golib/timer"
	"github.com/Twelveeee/self-feed/pkg/config"
	"github.com/Twelveeee/self-feed/pkg/llm"
	"github.com/Twelveeee/self-feed/pkg/model"
	"github.com/Twelveeee/self-feed/pkg/scraper"
)

// FetchRSSJob RSS抓取任务
// 为每个订阅源创建独立的定时器，按各自的interval抓取
type FetchRSSJob struct {
	cfg          *config.Config
	scraper      *scraper.Scraper
	processor    *llm.Processor
	cronJobs     map[int64]*timer.SimpleCron  // key: source_id
	cronContexts map[int64]context.CancelFunc // key: source_id
	mu           sync.RWMutex
	ctx          context.Context
	cancelFunc   context.CancelFunc
}

// NewFetchRSSJob 创建RSS抓取任务
func NewFetchRSSJob(cfg *config.Config) *FetchRSSJob {
	return &FetchRSSJob{
		cfg:          cfg,
		scraper:      scraper.NewScraper(cfg.Script.RSSHubEndpoint, cfg.Script.RSSHubAccessKey),
		processor:    llm.NewProcessor(cfg),
		cronJobs:     make(map[int64]*timer.SimpleCron),
		cronContexts: make(map[int64]context.CancelFunc),
	}
}

// Name 返回任务名称
func (j *FetchRSSJob) Name() string {
	return "FetchRSS"
}

// Start 启动任务
func (j *FetchRSSJob) Start(ctx context.Context) error {
	j.ctx, j.cancelFunc = context.WithCancel(context.Background())
	slog.InfoContext(ctx, "FetchRSSJob started")

	// 初始化：加载所有订阅源并注册cron任务
	if err := j.OnReload(j.ctx); err != nil {
		return err
	}

	// 立即抓取一次所有源
	j.fetchAllSources(j.ctx)

	return nil
}

// Stop 停止任务
func (j *FetchRSSJob) Stop() {
	if j.cancelFunc != nil {
		j.cancelFunc()
	}

	j.mu.Lock()
	defer j.mu.Unlock()

	// 取消所有正在执行的任务
	for _, cancel := range j.cronContexts {
		if cancel != nil {
			cancel()
		}
	}

	// 停止所有定时器
	for _, cron := range j.cronJobs {
		if cron != nil {
			cron.Stop()
		}
	}

	slog.Info("FetchRSSJob stopped")
}

// RunForSource 为指定订阅源执行任务
func (j *FetchRSSJob) RunForSource(ctx context.Context, sourceID int64) error {
	// 检查context是否已取消
	select {
	case <-ctx.Done():
		slog.InfoContext(ctx, "Fetch task cancelled", "source_id", sourceID)
		return ctx.Err()
	default:
	}

	// 获取最新的source信息
	feedSourceModel := model.NewFeedSourceModel(ctx)
	source, err := feedSourceModel.GetByID(sourceID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get source", "source_id", sourceID, "error", err)
		return err
	}

	// 检查是否启用
	if !source.Enabled {
		return nil
	}

	slog.InfoContext(ctx, "Fetching source", "name", source.Name, "url", source.URL)

	// 抓取RSS
	feeds, err := j.scraper.FetchFeed(ctx, source)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to fetch source", "name", source.Name, "error", err)
		return err
	}

	// 检查context（抓取RSS可能耗时较长）
	select {
	case <-ctx.Done():
		slog.InfoContext(ctx, "Fetch task cancelled after RSS fetch", "source_id", sourceID)
		return ctx.Err()
	default:
	}

	slog.InfoContext(ctx, "Fetched feeds from source", "count", len(feeds), "name", source.Name)

	feedModel := model.NewFeedModel(ctx)

	// 批量检查已存在的文章链接
	linkSet := make(map[string]bool)
	links := make([]string, 0, len(feeds))
	for _, feed := range feeds {
		if linkSet[feed.Link] {
			slog.WarnContext(ctx, "Duplicate link found", "link", feed.Link)
			continue
		}
		linkSet[feed.Link] = true
		links = append(links, feed.Link)
	}

	existingLinks, err := feedModel.GetExistingLinks(source.ID, links)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to check existing feeds", "error", err)
		return err
	}

	// 过滤出需要处理的新文章
	var newFeeds []*model.Feed
	for _, feed := range feeds {
		if !existingLinks[feed.Link] {
			newFeeds = append(newFeeds, feed)
		}
	}

	if len(newFeeds) == 0 {
		slog.InfoContext(ctx, "No new feeds to process", "source_id", sourceID, "name", source.Name)
		// 更新最后抓取时间
		if err := feedSourceModel.UpdateLastFetch(source.ID); err != nil {
			slog.ErrorContext(ctx, "Failed to update last fetch time", "error", err)
		}
		return nil
	}

	slog.InfoContext(ctx, "Processing new feeds", "count", len(newFeeds), "name", source.Name)

	// 使用 gtask 并发处理每篇文章
	g := &gtask.Group{
		Concurrent:    j.cfg.Script.Concurrent,
		AllowSomeFail: true,
	}

	for _, feed := range newFeeds {
		f := feed
		g.Go(func() error {
			// 检查context
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			// 检查内容是否为空，如果为空则跳过不保存
			if strings.TrimSpace(f.Content) == "" {
				slog.WarnContext(ctx, "Feed content is empty, skipping",
					"feed_link", f.Link,
					"feed_title", f.Title)
				return nil
			}

			// 保存文章
			if err := feedModel.Add(f); err != nil {
				slog.ErrorContext(ctx, "Failed to save feed", "feed_link", f.Link, "error", err)
				return err
			}

			// LLM处理
			processErr := j.processor.ProcessFeed(ctx, f, false)

			// 检查是否为 Moderation Block 错误
			if processErr != nil && isModerationBlockError(processErr) {
				slog.WarnContext(ctx, "Feed blocked by content moderation, marking as deleted",
					"feed_id", f.ID,
					"feed_link", f.Link,
					"error", processErr.Error())

				// 软删除该文章
				if deleteErr := feedModel.SoftDelete(f.ID); deleteErr != nil {
					slog.ErrorContext(ctx, "Failed to soft delete feed", "feed_id", f.ID, "error", deleteErr)
				} else {
					slog.InfoContext(ctx, "Feed marked as deleted due to moderation block", "feed_id", f.ID)
				}
				return nil
			}

			// 无论是否有错误，都尝试更新已生成的内容
			// 这样即使某些步骤失败，已经成功生成的内容也会被保存
			if err := feedModel.UpdateLLMResult(f.ID, f.Score, f.GeneratedTitle, f.Summary, f.SummaryHtml); err != nil {
				slog.ErrorContext(ctx, "Failed to update feed LLM result", "feed_id", f.ID, "error", err)
				return err
			}

			// 如果处理过程中有错误，记录日志但不影响整体流程
			if processErr != nil {
				slog.WarnContext(ctx, "Feed processed with partial errors", "feed_id", f.ID, "error", processErr)
			}

			return nil
		})
	}

	// 等待所有任务完成
	successCount, err := g.Wait()
	if err != nil {
		slog.ErrorContext(ctx, "Some feed processing tasks failed", "err", err, "successCount", successCount, "totalCount", len(newFeeds))
	}

	// 更新最后抓取时间
	if err := feedSourceModel.UpdateLastFetch(source.ID); err != nil {
		slog.ErrorContext(ctx, "Failed to update last fetch time", "error", err)
	}

	slog.InfoContext(ctx, "Processed new feeds from source", "successCount", successCount, "totalCount", len(newFeeds), "name", source.Name)
	return nil
}

// GetInterval 获取指定订阅源的调度间隔
func (j *FetchRSSJob) GetInterval(source *model.FeedSource) time.Duration {
	interval := source.Interval
	if interval <= 0 {
		interval = j.cfg.Script.DefaultInterval
	}
	return time.Duration(interval) * time.Second
}

// OnReload 重新加载订阅源配置
func (j *FetchRSSJob) OnReload(ctx context.Context) error {
	slog.InfoContext(ctx, "Reloading FetchRSSJob cron jobs...")

	// 获取所有启用的订阅源
	enabled := true
	sources, err := model.NewFeedSourceModel(ctx).GetList(&enabled)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get feed sources", "error", err)
		return err
	}

	// 构建当前应该存在的 source ID 集合
	currentSourceIDs := make(map[int64]*model.FeedSource)
	for _, source := range sources {
		currentSourceIDs[source.ID] = source
	}

	j.mu.Lock()
	defer j.mu.Unlock()

	// 停止并删除不再存在的 cron 任务
	for sourceID, cron := range j.cronJobs {
		if _, exists := currentSourceIDs[sourceID]; !exists {
			slog.InfoContext(ctx, "Stopping cron job for removed source", "source_id", sourceID)
			if cancel, ok := j.cronContexts[sourceID]; ok && cancel != nil {
				cancel()
			}
			cron.Stop()
			delete(j.cronJobs, sourceID)
			delete(j.cronContexts, sourceID)
		}
	}

	// 为新增的 source 创建 cron 任务
	for sourceID, source := range currentSourceIDs {
		if _, exists := j.cronJobs[sourceID]; exists {
			continue
		}

		interval := j.GetInterval(source)
		intervalMinutes := int(interval.Minutes())
		if intervalMinutes <= 0 {
			intervalMinutes = 1
		}

		slog.InfoContext(ctx, "Creating cron job for source",
			"source_id", sourceID,
			"name", source.Name,
			"interval_minutes", intervalMinutes)

		// 创建 cron 任务和独立的 context
		cron := timer.NewSimpleCron(time.Duration(intervalMinutes) * time.Minute)
		cronCtx, cronCancel := context.WithCancel(j.ctx)

		capturedSourceID := sourceID
		cron.AddJob(func() {
			j.RunForSource(cronCtx, capturedSourceID)
		})

		j.cronJobs[sourceID] = cron
		j.cronContexts[sourceID] = cronCancel
	}

	slog.InfoContext(ctx, "FetchRSSJob cron jobs reloaded", "total_sources", len(j.cronJobs))
	return nil
}

// fetchAllSources 立即抓取所有启用的订阅源
func (j *FetchRSSJob) fetchAllSources(ctx context.Context) {
	slog.InfoContext(ctx, "Starting initial fetch for all sources...")

	enabled := true
	sources, err := model.NewFeedSourceModel(ctx).GetList(&enabled)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get feed sources", "error", err)
		return
	}

	if len(sources) == 0 {
		slog.InfoContext(ctx, "No enabled sources to fetch")
		return
	}

	slog.InfoContext(ctx, "Found enabled sources", "count", len(sources))

	g := &gtask.Group{
		Concurrent:    j.cfg.Script.Concurrent,
		AllowSomeFail: true,
	}

	for _, source := range sources {
		sourceID := source.ID
		g.Go(func() error {
			j.RunForSource(ctx, sourceID)
			return nil
		})
	}

	successCount, err := g.Wait()
	if err != nil {
		slog.ErrorContext(ctx, "Some initial fetch tasks failed", "err", err, "successCount", successCount)
	}
	slog.InfoContext(ctx, "Initial fetch completed", "successCount", successCount, "totalCount", len(sources))
}
