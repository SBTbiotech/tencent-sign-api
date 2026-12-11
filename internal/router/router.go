package router

import (
	"gin-demo/internal/controller"
	"gin-demo/internal/middleware"

	"github.com/gin-gonic/gin"
)

// New 只负责「哪个 URL 交给哪个方法」以及中间件挂载，不含业务逻辑。
// 路径统一用中划线（kebab-case），符合 RESTful 约定。
func New(signFlowController *controller.SignFlowController) *gin.Engine {
	engine := gin.New()
	engine.Use(gin.Logger(), middleware.UseRecover(), middleware.UseTraceID())
	engine.MaxMultipartMemory = 8 << 20 // 8MB 内存缓冲，超出落临时文件

	apiGroup := engine.Group("/api")
	{
		// 创建签署流程：POST /api/sign-flows
		apiGroup.POST("/sign-flows", signFlowController.CreateSignFlow)
	}

	return engine
}
