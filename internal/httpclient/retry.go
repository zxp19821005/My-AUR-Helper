// retry.go 提供统一的重试与错误映射辅助（仅超时/连接失败可重试）。
package httpclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/zxp19821005/My-AUR-Helper/internal/apperr"
)

// DefaultMaxRetries 默认最大重试次数（不含首次）。
const DefaultMaxRetries = 3

// InitialDelay 首次重试等待时间。
const InitialDelay = time.Second

// IsTimeout 判断错误是否为请求超时。
func IsTimeout(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	var ue interface{ Timeout() bool }
	if errors.As(err, &ue) && ue.Timeout() {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
}

// IsConnectError 判断错误是否发生在连接阶段。
func IsConnectError(err error) bool {
	if err == nil {
		return false
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr)
}

// MapError 把 net/http 错误映射为 apperr.Error。
func MapError(err error) *apperr.Error {
	if err == nil {
		return nil
	}
	if ae, ok := apperr.As(err); ok {
		return ae
	}
	if IsTimeout(err) {
		return apperr.New(apperr.CodeNetworkTimeout, err.Error())
	}
	if IsConnectError(err) {
		return apperr.New(apperr.CodeNetworkConnect, err.Error())
	}
	if errors.Is(err, http.ErrSchemeMismatch) || errors.Is(err, http.ErrNotSupported) {
		return apperr.New(apperr.CodeNetworkError, err.Error())
	}
	return apperr.New(apperr.CodeNetworkError, err.Error())
}

// Retry 对可重试错误进行指数退避重试。
func Retry(ctx context.Context, maxRetries int, fn func() error) error {
	delay := InitialDelay
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		ae := MapError(err)
		if ae == nil || !ae.IsRetryable() || attempt == maxRetries {
			return ae
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return MapError(ctx.Err())
		case <-timer.C:
		}
		delay *= 2
	}
	if lastErr == nil {
		return apperr.New(apperr.CodeUnknown, "重试逻辑异常")
	}
	return MapError(lastErr)
}
