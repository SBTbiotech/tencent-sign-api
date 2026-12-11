package controller

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"

	"gin-demo/internal/coredict"
	"gin-demo/internal/dto"
	"gin-demo/internal/pkg/errs"
	"gin-demo/internal/pkg/resp"
	"gin-demo/internal/service"

	"github.com/gin-gonic/gin"
)

// SignFlowController 只做三件事：解析请求、调 service、渲染响应。
type SignFlowController struct {
	signFlowService *service.SignFlowService
}

// NewSignFlowController 组装签署流程控制器。
func NewSignFlowController(signFlowService *service.SignFlowService) *SignFlowController {
	return &SignFlowController{signFlowService: signFlowService}
}

// CreateSignFlow 处理 POST /api/sign-flows。
// 入参是 multipart/form-data：file 为文档本体，params 为 JSON 字符串。
func (c *SignFlowController) CreateSignFlow(ctx *gin.Context) {
	fileHeader, err := ctx.FormFile("file")
	if err != nil {
		resp.FailByCode(ctx, http.StatusBadRequest, coredict.CommonResponseCodeEnumInvalidParam, "缺少 file 字段")
		return
	}
	if message := validateSignFlowFileSize(fileHeader.Filename, fileHeader.Size); message != "" {
		resp.FailByCode(ctx, http.StatusBadRequest, coredict.CommonResponseCodeEnumFileTooLarge, message)
		return
	}

	fileContent, err := readUploadFile(fileHeader)
	if err != nil {
		resp.FailByCode(ctx, http.StatusInternalServerError, coredict.CommonResponseCodeEnumInternalError, "读取上传文件失败: "+err.Error())
		return
	}

	var request dto.CreateSignFlowRequest
	if err := json.Unmarshal([]byte(ctx.PostForm("params")), &request); err != nil {
		resp.FailByCode(ctx, http.StatusBadRequest, coredict.CommonResponseCodeEnumInvalidParam, "params 不是合法 JSON: "+err.Error())
		return
	}
	if message := validateSignFlowName(request.FlowName); message != "" {
		resp.FailByCode(ctx, http.StatusBadRequest, coredict.CommonResponseCodeEnumInvalidParam, message)
		return
	}
	if message := validateSignFlowApprovers(request.Approvers); message != "" {
		resp.FailByCode(ctx, http.StatusBadRequest, coredict.CommonResponseCodeEnumInvalidParam, message)
		return
	}
	if message := validateSignFlowDeadlineDays(request.DeadlineDays); message != "" {
		resp.FailByCode(ctx, http.StatusBadRequest, coredict.CommonResponseCodeEnumInvalidParam, message)
		return
	}

	response, err := c.signFlowService.CreateSignFlow(ctx.Request.Context(), request, fileHeader.Filename, fileContent)
	if err != nil {
		bizError := errs.AsError(err)
		resp.FailByCode(ctx, bizError.HTTPStatus, coredict.CommonResponseCodeEnum(bizError.Code), bizError.Error())
		return
	}
	resp.SuccessByData(ctx, response)
}

// readUploadFile 把上传的文档整份读进内存，腾讯侧要求 base64 全量提交。
func readUploadFile(fileHeader *multipart.FileHeader) ([]byte, error) {
	file, err := fileHeader.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}
