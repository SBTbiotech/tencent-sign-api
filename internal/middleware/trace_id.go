package middleware

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gin-gonic/gin"
)

// TraceIDHeader 是请求头里透传链路 ID 的字段名。
const TraceIDHeader = "X-Trace-Id"

// TraceIDContextKey 是 trace id 在 gin.Context 里的键。
const TraceIDContextKey = "trace_id"

// UseTraceID 给每个请求挂一个链路 ID：上游传了就用上游的，没传就生成一个并回写响应头。
func UseTraceID() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		traceID := ctx.GetHeader(TraceIDHeader)
		if traceID == "" {
			traceID = newTraceID()
		}
		ctx.Set(TraceIDContextKey, traceID)
		ctx.Header(TraceIDHeader, traceID)
		ctx.Next()
	}
}

// newTraceID 生成 16 字节随机数的十六进制串，够用且不引入额外依赖。
func newTraceID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "trace-fallback"
	}
	return hex.EncodeToString(buffer)
}
