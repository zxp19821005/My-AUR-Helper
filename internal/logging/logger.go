// logger.go 实现带日期分割、大小轮转与旧文件清理的文件日志记录器。
package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Settings 是日志轮转配置。
type Settings struct {
	MaxSize  int64
	MaxFiles int
}

// DefaultSettings 返回默认轮转配置（10MB / 7 个文件）。
func DefaultSettings() Settings {
	return Settings{MaxSize: 10 * 1024 * 1024, MaxFiles: 7}
}

var (
	mu       sync.Mutex
	settings = DefaultSettings()
	cur      *writerState
)

type writerState struct {
	dir      string
	prefix   string
	date     string
	file     *os.File
	fileSize int64
}

// Init 初始化全局日志文件记录器（创建目录并打开当天文件）。
func Init(dir, prefix string, maxSize int64, maxFiles int) error {
	if dir == "" {
		dir = DefaultLogDir()
	}
	if prefix == "" {
		prefix = "applog"
	}
	if maxSize <= 0 {
		maxSize = DefaultSettings().MaxSize
	}
	if maxFiles <= 0 {
		maxFiles = DefaultSettings().MaxFiles
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	settings = Settings{MaxSize: maxSize, MaxFiles: maxFiles}
	cur = &writerState{dir: dir, prefix: prefix}
	return openDayLocked(time.Now())
}

// UpdateSettings 运行时更新轮转配置。
func UpdateSettings(maxSize int64, maxFiles int) {
	mu.Lock()
	defer mu.Unlock()
	if maxSize > 0 {
		settings.MaxSize = maxSize
	}
	if maxFiles > 0 {
		settings.MaxFiles = maxFiles
	}
}

// Close 刷新并关闭当前日志文件。
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if cur != nil && cur.file != nil {
		_ = cur.file.Sync()
		_ = cur.file.Close()
		cur.file = nil
	}
}

// writeLine 写入一行日志：同时输出到 stdout 并写入当天文件（必要时轮转/切日）。
func writeLine(level, module, message string) {
	now := time.Now()
	line := fmt.Sprintf("%s - %s: [%s] %s",
		now.Format("2006-01-02 15:04:05.000"), level, module, message)
	fmt.Println(line)

	mu.Lock()
	defer mu.Unlock()
	if cur == nil {
		return
	}
	date := now.Format("2006-01-02")
	if cur.date != date {
		closeLocked()
		_ = openDayLocked(now)
		cleanupLocked(cur.dir, cur.prefix, settings.MaxFiles)
	}
	if cur.file == nil {
		_ = openDayLocked(now)
	}
	if cur.fileSize > settings.MaxSize {
		closeLocked()
		rotateLocked(cur.dir, cur.prefix, cur.date)
		_ = openDayLocked(now)
	}
	if cur.file != nil {
		n, err := cur.file.WriteString(line + "\n")
		if err == nil {
			cur.fileSize += int64(n)
		}
	}
}

func closeLocked() {
	if cur != nil && cur.file != nil {
		_ = cur.file.Sync()
		_ = cur.file.Close()
		cur.file = nil
	}
}

func currentPath(dir, prefix, date string) string {
	return filepath.Join(dir, fmt.Sprintf("%s-%s.log", prefix, date))
}

func openDayLocked(now time.Time) error {
	date := now.Format("2006-01-02")
	path := currentPath(cur.dir, cur.prefix, date)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		cur.file = nil
		return err
	}
	info, _ := f.Stat()
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	cur.date = date
	cur.file = f
	cur.fileSize = size
	return nil
}

func rotateLocked(dir, prefix, date string) {
	src := currentPath(dir, prefix, date)
	for counter := 0; ; counter++ {
		dst := filepath.Join(dir, fmt.Sprintf("%s-%s.%d.log", prefix, date, counter))
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			_ = os.Rename(src, dst)
			return
		}
	}
}

func cleanupLocked(dir, prefix string, maxFiles int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	prefixDash := prefix + "-"
	type item struct {
		path string
		mod  time.Time
	}
	var files []item
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefixDash) || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, item{path: filepath.Join(dir, name), mod: info.ModTime()})
	}
	if len(files) <= maxFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	for _, f := range files[:len(files)-maxFiles] {
		_ = os.Remove(f.path)
	}
}

// Debugf 记录 DEBUG 级别日志。
func Debugf(module, format string, args ...any) {
	writeLine("DEBUG", module, fmt.Sprintf(format, args...))
}

// Infof 记录 INFO 级别日志。
func Infof(module, format string, args ...any) {
	writeLine("INFO", module, fmt.Sprintf(format, args...))
}

// Warnf 记录 WARN 级别日志。
func Warnf(module, format string, args ...any) {
	writeLine("WARN", module, fmt.Sprintf(format, args...))
}

// Errorf 记录 ERROR 级别日志。
func Errorf(module, format string, args ...any) {
	writeLine("ERROR", module, fmt.Sprintf(format, args...))
}
