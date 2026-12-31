// reader.go 实现日志文件路径解析、条目读取（含增量读取）与当天日志清空。
package logging

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
)

// FileLogEntry 是从日志文件解析出的一条日志。
type FileLogEntry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Module    string `json:"module"`
	Message   string `json:"message"`
}

// DefaultLogDir 返回默认日志目录：<配置根目录>/logs。
func DefaultLogDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "com.zxp19821005.aur-helper", "logs")
}

// ExpandTilde 将路径前缀 ~ 展开为用户主目录。
func ExpandTilde(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		if path == "~" {
			return home
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// ParseLogLine 解析单行日志：YYYY-MM-DD HH:MM:SS.mmm - 级别: [模块] 消息。
func ParseLogLine(line string) (FileLogEntry, bool) {
	parts := strings.SplitN(line, " - ", 2)
	if len(parts) != 2 {
		return FileLogEntry{}, false
	}
	timestamp := strings.TrimSpace(parts[0])
	rest := parts[1]
	sep := strings.Index(rest, ": [")
	if sep < 0 {
		return FileLogEntry{}, false
	}
	level := strings.TrimSpace(rest[:sep])
	after := rest[sep+3:]
	module, message := after, ""
	if end := strings.Index(after, "] "); end >= 0 {
		module = after[:end]
		message = after[end+2:]
	}
	return FileLogEntry{Timestamp: timestamp, Level: level, Module: module, Message: message}, true
}

// findLatestLogFile 优先当天文件，否则取最近修改的匹配文件。
func findLatestLogFile(logDir, prefix, today string) (string, bool) {
	todayFile := filepath.Join(logDir, prefix+"-"+today+".log")
	if _, err := os.Stat(todayFile); err == nil {
		return todayFile, true
	}
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return "", false
	}
	prefixDash := prefix + "-"
	type cand struct {
		path string
		mod  time.Time
	}
	var files []cand
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefixDash) || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, cand{filepath.Join(logDir, name), info.ModTime()})
	}
	if len(files) == 0 {
		return "", false
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	return files[len(files)-1].path, true
}

// ReadLogEntries 读取日志文件并按文件顺序返回最近 limit 条（与旧版一致）。
func ReadLogEntries(logDir, prefix string, limit int) ([]FileLogEntry, error) {
	if logDir == "" {
		logDir = DefaultLogDir()
	}
	if prefix == "" {
		prefix = "applog"
	}
	logDir = ExpandTilde(logDir)
	today := time.Now().Format("2006-01-02")
	target, ok := findLatestLogFile(logDir, prefix, today)
	if !ok {
		return []FileLogEntry{}, nil
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, apperr.Newf(apperr.CodeFileOperation, "打开日志文件失败: %v", err)
	}
	defer f.Close()
	var entries []FileLogEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if e, ok := ParseLogLine(sc.Text()); ok {
			entries = append(entries, e)
		}
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	return entries, nil
}

// ReadNewLogEntries 从上次字节偏移增量读取新增日志。
func ReadNewLogEntries(logDir, prefix string, lastPosition int64, lastFile string, limit int) ([]FileLogEntry, int64, string, error) {
	if logDir == "" {
		logDir = DefaultLogDir()
	}
	if prefix == "" {
		prefix = "applog"
	}
	logDir = ExpandTilde(logDir)
	today := time.Now().Format("2006-01-02")
	target, ok := findLatestLogFile(logDir, prefix, today)
	if !ok {
		return []FileLogEntry{}, 0, "", nil
	}
	currentFile := filepath.Base(target)
	position := lastPosition
	if currentFile != lastFile {
		position = 0
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, 0, "", apperr.Newf(apperr.CodeFileOperation, "打开日志文件失败: %v", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, 0, "", apperr.Newf(apperr.CodeFileOperation, "获取文件元数据失败: %v", err)
	}
	fileSize := info.Size()
	if position > fileSize {
		position = 0
	}
	if position == fileSize {
		return []FileLogEntry{}, position, currentFile, nil
	}
	if _, err := f.Seek(position, io.SeekStart); err != nil {
		return nil, 0, "", apperr.Newf(apperr.CodeFileOperation, "定位文件位置失败: %v", err)
	}
	reader := bufio.NewReader(f)
	var entries []FileLogEntry
	newPos := position
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			trimmed := strings.TrimRight(line, "\r\n")
			newPos += int64(len(line))
			if e, ok := ParseLogLine(trimmed); ok {
				entries = append(entries, e)
			}
			if limit > 0 && len(entries) >= limit {
				break
			}
		}
		if err != nil {
			break
		}
	}
	return entries, newPos, currentFile, nil
}

// ClearTodayLog 清空当天日志文件内容。
func ClearTodayLog(logDir, prefix string) error {
	if logDir == "" {
		logDir = DefaultLogDir()
	}
	if prefix == "" {
		prefix = "applog"
	}
	logDir = ExpandTilde(logDir)
	today := time.Now().Format("2006-01-02")
	path := filepath.Join(logDir, prefix+"-"+today+".log")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return apperr.Newf(apperr.CodeFileOperation, "清空日志文件失败: %v", err)
	}
	return f.Close()
}
