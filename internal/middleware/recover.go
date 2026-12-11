package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"gin-demo/internal/coredict"
	"gin-demo/internal/pkg/resp"

	"github.com/gin-gonic/gin"
)

// UseRecover 兜住 panic，保证接口始终返回统一结构的响应，而不是裸 500 空响应。
func UseRecover() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				traceID, _ := ctx.Get(TraceIDContextKey)
				log.Printf("[panic] trace_id=%v err=%v\n%s", traceID, recovered, debug.Stack())
				resp.FailByCode(ctx, http.StatusInternalServerError, coredict.CommonResponseCodeEnumInternalError, "服务内部错误")
				ctx.Abort()
			}
		}()
		ctx.Next()
	}
}
