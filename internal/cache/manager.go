// manager.go 实现内存缓存主体：按域缓存、LRU 淘汰、TTL 过期、落盘与统计。
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// entry 是单条内存缓存记录。
type entry struct {
	data         json.RawMessage
	createdAt    int64
	expiresAt    int64
	dirty        bool
	lastAccessed int64
}

// DomainStats 是单个缓存域的运行状态。
type DomainStats struct {
	Domain     string `json:"domain"`
	Label      string `json:"label"`
	Loaded     bool   `json:"loaded"`
	Size       int    `json:"size"`
	CreatedAt  *int64 `json:"created_at,omitempty"`
	ExpiresAt  *int64 `json:"expires_at,omitempty"`
	Persistent bool   `json:"persistent"`
	FileSize   int64  `json:"file_size"`
}

// Stats 是内存缓存整体统计。
type Stats struct {
	Enabled           bool          `json:"enabled"`
	MaxEntries        int           `json:"max_entries"`
	TTLSecs           int64         `json:"ttl_secs"`
	WriteIntervalSecs uint64        `json:"write_interval_secs"`
	CacheDir          string        `json:"cache_dir"`
	Domains           []DomainStats `json:"domains"`
	TotalEntries      int           `json:"total_entries"`
}

// Manager 是内存缓存管理器。
type Manager struct {
	config  Config
	entries map[Domain]*entry
}

// NewManager 创建缓存管理器。
func NewManager(config Config) *Manager {
	return &Manager{
		config:  config,
		entries: make(map[Domain]*entry),
	}
}

// Config 返回当前缓存配置。
func (m *Manager) Config() Config { return m.config }

// LoadFromDisk 启动时从磁盘加载未过期缓存条目。
func (m *Manager) LoadFromDisk() error {
	if !m.config.Enabled {
		return nil
	}
	now := time.Now().Unix()
	for _, domain := range AllDomains() {
		if !domain.Persistent() {
			continue
		}
		if _, ok := m.entries[domain]; ok {
			continue
		}
		path := filepath.Join(m.config.Dir, domain.FileName()+".json")
		pc, err := loadFile(path)
		if err != nil {
			return err
		}
		if pc == nil {
			continue
		}
		if pc.Meta.ExpiresAt != 0 && pc.Meta.ExpiresAt <= now {
			continue
		}
		m.entries[domain] = &entry{
			data:         pc.Data,
			createdAt:    pc.Meta.CreatedAt,
			expiresAt:    pc.Meta.ExpiresAt,
			dirty:        false,
			lastAccessed: now,
		}
	}
	return nil
}

// GetOrLoad 读取缓存：命中且未过期直接返回；miss 时执行 loader 回源并填充。
func GetOrLoad[T any](m *Manager, domain Domain, loader func() (T, error)) (T, error) {
	var zero T
	if !m.config.Enabled {
		return loader()
	}
	now := time.Now().Unix()
	if e, ok := m.entries[domain]; ok {
		if e.expiresAt == 0 || e.expiresAt > now {
			e.lastAccessed = now
			var out T
			if err := json.Unmarshal(e.data, &out); err != nil {
				return zero, err
			}
			return out, nil
		}
		delete(m.entries, domain)
	}
	data, err := loader()
	if err != nil {
		return zero, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return zero, err
	}
	expiresAt := int64(0)
	if m.config.TTLSecs > 0 {
		expiresAt = now + m.config.TTLSecs
	}
	m.entries[domain] = &entry{
		data:         raw,
		createdAt:    now,
		expiresAt:    expiresAt,
		dirty:        true,
		lastAccessed: now,
	}
	m.evictIfNeeded()
	return data, nil
}

// Invalidate 使指定缓存域失效。
func (m *Manager) Invalidate(domain Domain) {
	delete(m.entries, domain)
}

// Flush 将脏缓存条目写盘（仅持久化域），返回实际写入的域数量。
func (m *Manager) Flush() (int, error) {
	if !m.config.Enabled {
		return 0, nil
	}
	written := 0
	for domain, e := range m.entries {
		if !domain.Persistent() || !e.dirty {
			continue
		}
		path := filepath.Join(m.config.Dir, domain.FileName()+".json")
		if err := saveFile(path, domain, e.data, e.expiresAt); err != nil {
			return written, err
		}
		e.dirty = false
		written++
	}
	return written, nil
}

// Clear 清空内存缓存与磁盘缓存文件。
func (m *Manager) Clear() error {
	m.entries = make(map[Domain]*entry)
	for _, domain := range AllDomains() {
		if !domain.Persistent() {
			continue
		}
		path := filepath.Join(m.config.Dir, domain.FileName()+".json")
		if err := removeFile(path); err != nil {
			return err
		}
	}
	return nil
}

// Stats 生成缓存统计信息。
func (m *Manager) Stats() Stats {
	domains := make([]DomainStats, 0, len(AllDomains()))
	total := 0
	for _, domain := range AllDomains() {
		e, ok := m.entries[domain]
		ds := DomainStats{
			Domain:     domain.FileName(),
			Label:      domain.Label(),
			Loaded:     ok,
			Persistent: domain.Persistent(),
			FileSize:   m.diskFileSize(domain),
		}
		if ok {
			ds.Size = rawJSONSize(e.data)
			created := e.createdAt
			expires := e.expiresAt
			ds.CreatedAt = &created
			ds.ExpiresAt = &expires
			total += ds.Size
		}
		domains = append(domains, ds)
	}
	return Stats{
		Enabled:           m.config.Enabled,
		MaxEntries:        m.config.MaxEntries,
		TTLSecs:           m.config.TTLSecs,
		WriteIntervalSecs: m.config.WriteIntervalSecs,
		CacheDir:          m.config.Dir,
		Domains:           domains,
		TotalEntries:      total,
	}
}

func (m *Manager) evictIfNeeded() {
	if len(m.entries) <= m.config.MaxEntries {
		return
	}
	var victim Domain
	found := false
	var oldest int64
	for domain, e := range m.entries {
		if !found || e.lastAccessed < oldest {
			oldest = e.lastAccessed
			victim = domain
			found = true
		}
	}
	if found {
		delete(m.entries, victim)
	}
}

func (m *Manager) diskFileSize(domain Domain) int64 {
	info, err := os.Stat(filepath.Join(m.config.Dir, domain.FileName()+".json"))
	if err != nil {
		return 0
	}
	return info.Size()
}
