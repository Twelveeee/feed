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
)

// ReprocessLLMJob LLM重处理任务
// 定期查找未完成LLM处理的文章并重新处理
type ReprocessLLMJob struct {
	cfg       *config.Config
	processor *llm.Processor
	cron      *timer.SimpleCron
	ctx       context.Context
	cancel    context.CancelFunc
	running   bool       // 是否正在运行
	mu        sync.Mutex // 保护 running 标志
}

// NewReprocessLLMJob 创建LLM重处理任务
func NewReprocessLLMJob(cfg *config.Config) *ReprocessLLMJob {
	return &ReprocessLLMJob{
		cfg:       cfg,
		processor: llm.NewProcessor(cfg),
	}
}

// Name 返回任务名称
func (j *ReprocessLLMJob) Name() string {
	return "ReprocessLLM"
}

// Start 启动任务
func (j *ReprocessLLMJob) Start(ctx context.Context) error {
	j.ctx, j.cancel = context.WithCancel(context.Background())
	slog.InfoContext(ctx, "ReprocessLLMJob started", "interval", j.Interval())

	// 立即执行一次
	if err := j.Run(j.ctx); err != nil {
		slog.ErrorContext(ctx, "Initial reprocess failed", "error", err)
		// 不返回错误，继续启动定时器
	}

	// 创建定时器
	j.cron = timer.NewSimpleCron(j.Interval())
	j.cron.AddJob(func() {
		if err := j.Run(j.ctx); err != nil {
			slog.ErrorContext(j.ctx, "ReprocessLLMJob failed", "error", err)
		}
	})

	return nil
}

// Stop 停止任务
func (j *ReprocessLLMJob) Stop() {
	if j.cancel != nil {
		j.cancel()
	}
	if j.cron != nil {
		j.cron.Stop()
	}
	slog.Info("ReprocessLLMJob stopped")
}

// Run 执行任务
func (j *ReprocessLLMJob) Run(ctx context.Context) error {
	// 防重入检查
	j.mu.Lock()
	if j.running {
		slog.WarnContext(ctx, "ReprocessLLMJob is already running, skipping this execution")
		j.mu.Unlock()
		return nil
	}
	j.running = true
	j.mu.Unlock()

	// 执行完成后释放锁
	defer func() {
		j.mu.Lock()
		j.running = false
		j.mu.Unlock()
	}()

	slog.InfoContext(ctx, "Starting reprocess incomplete feeds cycle...")

	feedModel := model.NewFeedModel(ctx)

	// 获取未完成 LLM 处理的文章，每次处理最多 100 篇
	feeds, err := feedModel.GetIncompleteLLMFeeds(100)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get incomplete LLM feeds", "error", err)
		return err
	}

	if len(feeds) == 0 {
		slog.InfoContext(ctx, "No incomplete feeds found")
		return nil
	}

	slog.InfoContext(ctx, "Found incomplete feeds", "count", len(feeds))

	// 使用 gtask 控制并发
	g := &gtask.Group{
		Concurrent:    j.cfg.Script.Concurrent,
		AllowSomeFail: true,
	}

	for _, feed := range feeds {
		f := feed
		g.Go(func() error {
			// 检查内容是否为空，如果为空则软删除
			if strings.TrimSpace(f.Content) == "" {
				slog.WarnContext(ctx, "Feed content is empty during reprocess, marking as deleted",
					"feed_id", f.ID)

				// 软删除该文章
				if deleteErr := feedModel.SoftDelete(f.ID); deleteErr != nil {
					slog.ErrorContext(ctx, "Failed to soft delete feed", "feed_id", f.ID, "error", deleteErr)
				} else {
					slog.InfoContext(ctx, "Feed marked as deleted due to empty content", "feed_id", f.ID)
				}
				return nil
			}

			// 重新进行 LLM 处理
			if err := j.processor.ProcessFeed(ctx, f, false); err != nil {
				// 检查是否为 Moderation Block 错误
				if isModerationBlockError(err) {
					slog.WarnContext(ctx, "Feed blocked by content moderation, marking as deleted",
						"feed_id", f.ID,
						"error", err.Error())

					// 软删除该文章
					if deleteErr := feedModel.SoftDelete(f.ID); deleteErr != nil {
						slog.ErrorContext(ctx, "Failed to soft delete feed", "feed_id", f.ID, "error", deleteErr)
					} else {
						slog.InfoContext(ctx, "Feed marked as deleted due to moderation block", "feed_id", f.ID)
					}
					return nil // 不返回错误，避免影响其他文章处理
				}

				slog.ErrorContext(ctx, "Failed to reprocess feed with LLM", "feed_id", f.ID, "error", err)
				return err
			}

			// 更新 LLM 处理结果
			if err := feedModel.UpdateLLMResult(f.ID, f.Score, f.GeneratedTitle, f.Summary, f.SummaryHtml); err != nil {
				slog.ErrorContext(ctx, "Failed to update feed LLM result", "feed_id", f.ID, "error", err)
				return err
			}

			slog.InfoContext(ctx, "Successfully reprocessed feed", "feed_id", f.ID)
			return nil
		})
	}

	// 等待所有任务完成
	successCount, err := g.Wait()
	if err != nil {
		slog.ErrorContext(ctx, "Some reprocess tasks failed", "err", err, "successCount", successCount)
	}
	slog.InfoContext(ctx, "Reprocess cycle completed", "successCount", successCount, "totalCount", len(feeds))
	return nil
}

// Interval 返回执行间隔
func (j *ReprocessLLMJob) Interval() time.Duration {
	interval := j.cfg.Script.ReprocessInterval
	if interval <= 0 {
		interval = 5 // 默认5分钟
	}
	return time.Duration(interval) * time.Minute
}
