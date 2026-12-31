// logs.go 提供日志读取、增量读取、清空与运行时轮转设置服务。
package service

import (
	"github.com/zxp19821005/My-AUR-Helper/internal/logging"
	"github.com/zxp19821005/My-AUR-Helper/internal/store"
	"strings"
)

// LogService 封装文件日志操作。
type LogService struct {
	Store *store.Store
}

// LogConfig 返回日志目录与前缀（按 settings 解析，留空用默认值）。
func (s *LogService) LogConfig() (dir, prefix string) {
	dir = settingString(s.Store, "log_dir", "")
	if dir == "" {
		dir = logging.DefaultLogDir()
	}
	prefix = settingString(s.Store, "log_prefix", "applog")
	return dir, prefix
}

// GetLogs 返回最近 limit 条日志（limit<=0 时为 500）。
func (s *LogService) GetLogs(limit int) ([]logging.FileLogEntry, error) {
	if limit <= 0 {
		limit = 500
	}
	dir, prefix := s.LogConfig()
	return logging.ReadLogEntries(dir, prefix, limit)
}

// NewLogsResponse 是增量读取日志的响应。
type NewLogsResponse struct {
	Entries     []logging.FileLogEntry `json:"entries"`
	NewPosition int64                  `json:"new_position"`
	CurrentFile string                 `json:"current_file"`
}

// GetNewLogs 增量读取新增日志（limit<=0 时为 100）。
func (s *LogService) GetNewLogs(lastPosition int64, lastFile string, limit int) (*NewLogsResponse, error) {
	if limit <= 0 {
		limit = 100
	}
	dir, prefix := s.LogConfig()
	entries, pos, file, err := logging.ReadNewLogEntries(dir, prefix, lastPosition, lastFile, limit)
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = []logging.FileLogEntry{}
	}
	return &NewLogsResponse{Entries: entries, NewPosition: pos, CurrentFile: file}, nil
}

// ClearLogs 清空当天日志文件。
func (s *LogService) ClearLogs() error {
	dir, prefix := s.LogConfig()
	return logging.ClearTodayLog(dir, prefix)
}

// ApplyLogSettings 运行时更新日志轮转设置。
func (s *LogService) ApplyLogSettings(maxSize int64, maxFiles int) {
	logging.UpdateSettings(maxSize, maxFiles)
}

// LogAttachment 是日志诊断上传信息（目录/前缀/轮转配置），供设置页展示。
type LogAttachment struct {
	Dir      string `json:"dir"`
	Prefix   string `json:"prefix"`
	MaxSize  int64  `json:"max_size"`
	MaxFiles int    `json:"max_files"`
}

// GetLogSettings 返回当前日志配置。
func (s *LogService) GetLogSettings() LogAttachment {
	dir, prefix := s.LogConfig()
	maxSize := int64(settingInt(s.Store, "log_max_size", 10*1024*1024))
	maxFiles := settingInt(s.Store, "log_max_files", 7)
	return LogAttachment{Dir: dir, Prefix: prefix, MaxSize: maxSize, MaxFiles: maxFiles}
}

// FrontendLog 写入前端来源日志（对应旧 frontend_log 命令），不持久化敏感信息。
func (s *LogService) FrontendLog(level, message string) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		logging.Debugf("frontend", "%s", message)
	case "warn", "warning":
		logging.Warnf("frontend", "%s", message)
	case "error":
		logging.Errorf("frontend", "%s", message)
	default:
		logging.Infof("frontend", "%s", message)
	}
}
