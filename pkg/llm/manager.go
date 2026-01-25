package llm

import (
	"net/http"
	"sync"

	"github.com/Twelveeee/self-feed/pkg/config"
)

// Manager LLM管理器，负责管理所有LLM客户端
type Manager struct {
	clients map[string]*Client // key: LLM名称
	mu      sync.RWMutex
}

var (
	globalManager *Manager
	once          sync.Once
)

// GetManager 获取全局LLM管理器（单例）
func GetManager() *Manager {
	once.Do(func() {
		globalManager = &Manager{
			clients: make(map[string]*Client),
		}
	})
	return globalManager
}

// GetClient 获取或创建指定LLM的客户端
// 同一个LLM配置只会创建一个Client实例，共享限速器
func (m *Manager) GetClient(cfg *config.LLMConfig) *Client {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 如果已存在，直接返回
	if client, exists := m.clients[cfg.Name]; exists {
		return client
	}

	// 创建新的客户端
	client := &Client{
		cfg:        cfg,
		httpClient: &http.Client{},
		limiter:    NewRateLimiter(cfg.RPM),
	}
	m.clients[cfg.Name] = client
	return client
}

// Close 关闭所有客户端
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, client := range m.clients {
		client.Close()
	}
	m.clients = make(map[string]*Client)
}
