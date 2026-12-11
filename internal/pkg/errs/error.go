package errs

import (
	"errors"
	"net/http"

	"gin-demo/internal/coredict"
)

// Error 是业务错误，携带 HTTP 状态码与业务状态码，controller 直接据此渲染响应。
type Error struct {
	HTTPStatus int
	Code       int
	Message    string
	Cause      error
}

// Error 实现 error 接口，输出消息并带上原始错误链，便于排查。
func (e *Error) Error() string {
	if e.Cause != nil {
		return e.Message + ": " + e.Cause.Error()
	}
	return e.Message
}

// Unwrap 让 errors.Is / errors.As 能穿透到原始错误。
func (e *Error) Unwrap() error {
	return e.Cause
}

// NewInvalidParamError 构造参数错误（HTTP 400）。
func NewInvalidParamError(message string, cause error) *Error {
	return &Error{
		HTTPStatus: http.StatusBadRequest,
		Code:       coredict.CommonResponseCodeEnumInvalidParam.Code(),
		Message:    message,
		Cause:      cause,
	}
}

// NewInternalError 构造服务内部错误（HTTP 500）。
func NewInternalError(message string, cause error) *Error {
	return &Error{
		HTTPStatus: http.StatusInternalServerError,
		Code:       coredict.CommonResponseCodeEnumInternalError.Code(),
		Message:    message,
		Cause:      cause,
	}
}

// NewUpstreamError 构造上游调用失败错误（HTTP 502）。
func NewUpstreamError(message string, cause error) *Error {
	return &Error{
		HTTPStatus: http.StatusBadGateway,
		Code:       coredict.CommonResponseCodeEnumUpstreamFailed.Code(),
		Message:    message,
		Cause:      cause,
	}
}

// AsError 把普通 error 归一化成 *Error，非业务错误按内部错误处理。
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var bizError *Error
	if errors.As(err, &bizError) {
		return bizError
	}
	return NewInternalError(err.Error(), err)
}
