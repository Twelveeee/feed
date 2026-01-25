package script

import (
	"context"
	"time"

	"github.com/Twelveeee/self-feed/pkg/model"
)

// Job 定义任务接口
type Job interface {
	// Name 返回任务名称
	Name() string
	// Start 启动任务
	Start(ctx context.Context) error
	// Stop 停止任务
	Stop()
}

// PerSourceJob 为每个订阅源创建独立定时任务的Job
// 适用于RSS抓取等需要按源独立调度的场景
type PerSourceJob interface {
	Job
	// RunForSource 为指定订阅源执行任务
	RunForSource(ctx context.Context, sourceID int64) error
	// GetInterval 获取指定订阅源的调度间隔
	GetInterval(source *model.FeedSource) time.Duration
	// OnReload 当配置重新加载时调用
	OnReload(ctx context.Context) error
}

// CronJob 按固定时间间隔执行的Job
// 适用于数据清理、统计报告等全局性任务
type CronJob interface {
	Job
	// Run 执行任务
	Run(ctx context.Context) error
	// Interval 返回执行间隔
	Interval() time.Duration
}

// OnceJob 只执行一次的Job
// 适用于启动时的初始化任务
type OnceJob interface {
	Job
	// Run 执行任务
	Run(ctx context.Context) error
}
