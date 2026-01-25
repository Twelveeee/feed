package script

import (
	"context"
	"log/slog"
	"sync"

	"github.com/Twelveeee/self-feed/pkg/config"
	"github.com/Twelveeee/self-feed/pkg/llm"
	"github.com/Twelveeee/self-feed/pkg/script/jobs"
)

// Scheduler 任务调度器
type Scheduler struct {
	cfg      *config.Config
	jobs     []Job
	reloadCh chan struct{}
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

// NewScheduler 创建调度器
func NewScheduler(cfg *config.Config) *Scheduler {
	s := &Scheduler{
		cfg:      cfg,
		jobs:     make([]Job, 0),
		reloadCh: make(chan struct{}, 1),
		stopCh:   make(chan struct{}),
	}

	// 注册默认任务
	s.RegisterJob(jobs.NewFetchRSSJob(cfg))
	s.RegisterJob(jobs.NewReprocessLLMJob(cfg))

	return s
}

// RegisterJob 注册任务
func (s *Scheduler) RegisterJob(job Job) {
	s.jobs = append(s.jobs, job)
	slog.Info("Job registered", "name", job.Name())
}

// Start 启动调度器
func (s *Scheduler) Start(ctx context.Context) error {
	slog.InfoContext(ctx, "Scheduler started", "total_jobs", len(s.jobs))

	// 启动所有任务
	for _, job := range s.jobs {
		if err := job.Start(ctx); err != nil {
			slog.ErrorContext(ctx, "Failed to start job", "name", job.Name(), "error", err)
			return err
		}
	}

	// 启动事件循环
	s.wg.Add(1)
	go s.run(ctx)

	return nil
}

// Stop 停止调度器
func (s *Scheduler) Stop(ctx context.Context) {
	close(s.stopCh)

	// 停止所有任务
	for _, job := range s.jobs {
		job.Stop()
	}

	s.wg.Wait()

	// 关闭全局LLM管理器
	llm.GetManager().Close()
	slog.InfoContext(ctx, "Scheduler stopped")
}

// ReloadConfig 触发配置重新加载
func (s *Scheduler) ReloadConfig(ctx context.Context) {
	slog.InfoContext(ctx, "Triggering config reload...")
	select {
	case s.reloadCh <- struct{}{}:
		slog.InfoContext(ctx, "Reload signal sent successfully")
	default:
		slog.WarnContext(ctx, "Reload signal already pending, skipping")
	}
}

// run 事件循环
func (s *Scheduler) run(ctx context.Context) {
	defer s.wg.Done()

	for {
		select {
		case <-s.reloadCh:
			slog.InfoContext(ctx, "Received reload signal")
			s.handleReload(ctx)
		case <-s.stopCh:
			return
		case <-ctx.Done():
			return
		}
	}
}

// handleReload 处理配置重新加载
func (s *Scheduler) handleReload(ctx context.Context) {
	for _, job := range s.jobs {
		// 只有 PerSourceJob 需要重新加载
		if perSourceJob, ok := job.(PerSourceJob); ok {
			if err := perSourceJob.OnReload(ctx); err != nil {
				slog.ErrorContext(ctx, "Failed to reload job", "name", job.Name(), "error", err)
			}
		}
	}
}

// FetchSourceNow 立即抓取指定订阅源（提供向后兼容的API）
func (s *Scheduler) FetchSourceNow(ctx context.Context, sourceID int64) error {
	// 查找FetchRSSJob并执行
	for _, job := range s.jobs {
		if perSourceJob, ok := job.(PerSourceJob); ok && job.Name() == "FetchRSS" {
			return perSourceJob.RunForSource(ctx, sourceID)
		}
	}
	slog.WarnContext(ctx, "FetchRSS job not found")
	return nil
}
