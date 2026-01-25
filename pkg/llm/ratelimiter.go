package llm

import (
	"context"
	"sync"
	"time"
)

// RateLimiter 限速器接口
type RateLimiter struct {
	rpm      int           // 每分钟请求数
	interval time.Duration // 每个请求的间隔
	tokens   chan struct{} // 令牌桶
	stopCh   chan struct{}
	mu       sync.Mutex
	stopped  bool
}

// NewRateLimiter 创建限速器
func NewRateLimiter(rpm int) *RateLimiter {
	if rpm <= 0 {
		// 如果不限速，返回一个大容量的限速器
		rpm = 10000
	}

	interval := time.Minute / time.Duration(rpm)
	limiter := &RateLimiter{
		rpm:      rpm,
		interval: interval,
		tokens:   make(chan struct{}, rpm),
		stopCh:   make(chan struct{}),
	}

	// 初始化令牌桶
	for i := 0; i < rpm; i++ {
		limiter.tokens <- struct{}{}
	}

	// 启动令牌补充协程
	go limiter.refillTokens()

	return limiter
}

// refillTokens 定期补充令牌
func (r *RateLimiter) refillTokens() {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			select {
			case r.tokens <- struct{}{}:
				// 成功添加令牌
			default:
				// 令牌桶已满，跳过
			}
		case <-r.stopCh:
			return
		}
	}
}

// Wait 等待获取令牌
func (r *RateLimiter) Wait(ctx context.Context) error {
	select {
	case <-r.tokens:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-r.stopCh:
		return context.Canceled
	}
}

// Stop 停止限速器
func (r *RateLimiter) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.stopped {
		close(r.stopCh)
		r.stopped = true
	}
}
