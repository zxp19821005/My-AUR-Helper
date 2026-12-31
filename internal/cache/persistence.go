// persistence.go 负责内存缓存的磁盘读写（原子写 + JSON 序列化）。
package cache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Meta 是磁盘缓存文件元数据。
type Meta struct {
	Domain    string `json:"domain"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	Size      int    `json:"size"`
}

// Persisted 是磁盘缓存文件内容（meta + data）。
type Persisted struct {
	Meta Meta            `json:"meta"`
	Data json.RawMessage `json:"data"`
}

// loadFile 读取缓存文件；文件不存在返回 (nil, nil)。
func loadFile(path string) (*Persisted, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var pc Persisted
	if err := json.Unmarshal(content, &pc); err != nil {
		return nil, err
	}
	return &pc, nil
}

// saveFile 原子写入缓存文件（.tmp 后 rename）。
func saveFile(path string, domain Domain, data json.RawMessage, expiresAt int64) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	pc := Persisted{
		Meta: Meta{
			Domain:    domain.FileName(),
			CreatedAt: time.Now().Unix(),
			ExpiresAt: expiresAt,
			Size:      rawJSONSize(data),
		},
		Data: data,
	}
	pretty, err := json.MarshalIndent(pc, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, pretty, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// removeFile 删除缓存文件（不存在时静默成功）。
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// rawJSONSize 估算条目数：JSON 数组取长度，其余为 1。
func rawJSONSize(data json.RawMessage) int {
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err == nil {
		return len(arr)
	}
	return 1
}
