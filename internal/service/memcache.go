// memcache.go 提供内存缓存状态查询、立即写盘与清空服务。
package service

import "github.com/zxp19821005/My-AUR-Helper/internal/cache"

// MemoryCacheService 封装内存缓存管理操作。
type MemoryCacheService struct {
	Manager *cache.Manager
}

// Stats 返回内存缓存运行状态与各域统计。
func (s *MemoryCacheService) Stats() cache.Stats {
	return s.Manager.Stats()
}

// Flush 立即将脏缓存写盘，返回实际写入的缓存域数量。
func (s *MemoryCacheService) Flush() (int, error) {
	return s.Manager.Flush()
}

// Clear 清空内存缓存与磁盘缓存文件。
func (s *MemoryCacheService) Clear() error {
	return s.Manager.Clear()
}
