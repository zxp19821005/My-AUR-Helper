// apperr.go 定义应用统一错误码与错误类型（与旧版 AppError 序列化形状一致）。
package apperr

import (
	"errors"
	"fmt"
)

// Code 是错误类型码字符串（对应旧版 serde rename 的 type 字段）。
type Code string

const (
	CodeDatabaseNotFound  Code = "DATABASE_NOT_FOUND"
	CodeDatabaseCorrupted Code = "DATABASE_CORRUPTED"
	CodeDatabaseError     Code = "DATABASE_ERROR"
	CodeDatabaseLocked    Code = "DATABASE_LOCKED"
	CodeNetworkConnect    Code = "NETWORK_CONNECT"
	CodeNetworkTimeout    Code = "NETWORK_TIMEOUT"
	CodeNetworkError      Code = "NETWORK_ERROR"
	CodeFileNotFound      Code = "FILE_NOT_FOUND"
	CodeFileOperation     Code = "FILE_OPERATION"
	CodeFilePermission    Code = "FILE_PERMISSION"
	CodeSystemCommand     Code = "SYSTEM_COMMAND"
	CodeCommandNotFound   Code = "COMMAND_NOT_FOUND"
	CodePackageNotFound   Code = "PACKAGE_NOT_FOUND"
	CodeConfigError       Code = "CONFIG_ERROR"
	CodeAurSyncError      Code = "AUR_SYNC_ERROR"
	CodeVersionCheckError Code = "VERSION_CHECK_ERROR"
	CodeBackupError       Code = "BACKUP_ERROR"
	CodeParseError        Code = "PARSE_ERROR"
	CodeInvalidInput      Code = "INVALID_INPUT"
	CodeUnknown           Code = "UNKNOWN"
)

// Error 是应用统一错误：序列化形状为 {"type": "<CODE>", "message": "..."}。
type Error struct {
	Type    Code   `json:"type"`
	Message string `json:"message"`
}

// New 构造指定类型码的错误。
func New(code Code, message string) *Error {
	return &Error{Type: code, Message: message}
}

// Newf 构造带格式化消息的错误。
func Newf(code Code, format string, args ...any) *Error {
	return &Error{Type: code, Message: fmt.Sprintf(format, args...)}
}

// Error 实现 error 接口，输出与旧版 Display 文案一致的前缀格式。
func (e *Error) Error() string {
	return Prefix(e.Type) + e.Message
}

// IsRetryable 判断错误是否可重试：仅 NETWORK_TIMEOUT 与 NETWORK_CONNECT 可重试。
func (e *Error) IsRetryable() bool {
	return e.Type == CodeNetworkTimeout || e.Type == CodeNetworkConnect
}

// As 从错误链中提取 *Error。
func As(err error) (*Error, bool) {
	var ae *Error
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}

// CodeOf 返回错误类型码；非 *Error 视为 UNKNOWN。
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if ae, ok := As(err); ok {
		return ae.Type
	}
	return CodeUnknown
}

// Prefix 返回旧版各错误变体的显示前缀。
func Prefix(code Code) string {
	switch code {
	case CodeDatabaseNotFound:
		return "数据库文件不存在: "
	case CodeDatabaseCorrupted:
		return "数据库文件格式错误: "
	case CodeDatabaseError:
		return "数据库错误: "
	case CodeDatabaseLocked:
		return "数据库锁获取失败: "
	case CodeNetworkConnect:
		return "网络连接失败: "
	case CodeNetworkTimeout:
		return "网络请求超时: "
	case CodeNetworkError:
		return "网络请求错误: "
	case CodeFileNotFound:
		return "文件不存在: "
	case CodeFileOperation:
		return "文件操作失败: "
	case CodeFilePermission:
		return "文件权限不足: "
	case CodeSystemCommand:
		return "系统命令执行失败: "
	case CodeCommandNotFound:
		return "系统命令未找到: "
	case CodePackageNotFound:
		return "软件包不存在: "
	case CodeConfigError:
		return "配置错误: "
	case CodeAurSyncError:
		return "AUR 同步失败: "
	case CodeVersionCheckError:
		return "版本检查失败: "
	case CodeBackupError:
		return "备份操作失败: "
	case CodeParseError:
		return "数据解析失败: "
	case CodeInvalidInput:
		return "输入无效: "
	default:
		return ""
	}
}
