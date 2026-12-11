package resp

import (
	"net/http"

	"gin-demo/internal/coredict"

	"github.com/gin-gonic/gin"
)

// Response 是所有接口统一的返回体：状态码 + 消息 + 数据三层结构。
type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// SuccessByData 返回成功响应，data 为业务数据。
func SuccessByData(ctx *gin.Context, data any) {
	ctx.JSON(http.StatusOK, Response{
		Code:    coredict.CommonResponseCodeEnumSuccess.Code(),
		Message: coredict.CommonResponseCodeEnumSuccess.Desc(),
		Data:    data,
	})
}

// FailByCode 返回失败响应；message 为空时用枚举描述兜底。
func FailByCode(ctx *gin.Context, httpStatus int, code coredict.CommonResponseCodeEnum, message string) {
	if message == "" {
		message = code.Desc()
	}
	ctx.JSON(httpStatus, Response{
		Code:    code.Code(),
		Message: message,
		Data:    nil,
	})
}
