package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gin-demo/internal/coredict"
	"gin-demo/internal/dto"
	"gin-demo/internal/pkg/errs"
	"gin-demo/internal/repository"
)

// SignFlowServiceOption 是 SignFlowService 需要的那几项配置。
// 刻意不接收整个 config.Config：service 只绑定自己用到的值，不被配置结构绑死。
// 字段名保持厂商中立：换签署平台时这里不用动。
type SignFlowServiceOption struct {
	SelfOrgName    string // 本方企业全称，用于 is_self 回填
	SelfOrgID      string // 本方企业在签署平台上的唯一标识
	SelfOperatorID string // 本方经办人在签署平台上的唯一标识
}

// SignFlowService 编排「上传 → 转 PDF → 发起 → 取链接」这条业务流程。
// 它不知道 HTTP，也不知道任何签署平台 SDK，只知道 repository.SignPlatformRepository 这个接口。
type SignFlowService struct {
	signPlatformRepository repository.SignPlatformRepository
	option                 SignFlowServiceOption
}

// NewSignFlowService 组装签署流程服务。
func NewSignFlowService(signPlatformRepository repository.SignPlatformRepository, option SignFlowServiceOption) *SignFlowService {
	return &SignFlowService{signPlatformRepository: signPlatformRepository, option: option}
}

// CreateSignFlow 按上游请求创建一份签署流程，并返回首个签署人的签署链接。
// 入参用标准库 context：后面加 trace id、超时控制、被定时任务复用都不用改签名。
func (s *SignFlowService) CreateSignFlow(ctx context.Context, request dto.CreateSignFlowRequest, fileName string, fileContent []byte) (*dto.CreateSignFlowResponse, error) {
	approvers := s.buildSignFlowApprovers(request.Approvers)
	if len(approvers) == 0 {
		return nil, errs.NewInvalidParamError("approvers 不能为空", nil)
	}

	fileID, err := s.signPlatformRepository.UploadDocumentFile(ctx, fileName, fileContent)
	if err != nil {
		return nil, errs.NewUpstreamError("上传文件失败", err)
	}

	// PDF 直接发起；其余格式必须先转 PDF，否则腾讯侧无法发起签署流程。
	if !strings.EqualFold(filepath.Ext(fileName), ".pdf") {
		fileID, err = s.signPlatformRepository.ConvertDocumentToPDF(ctx, fileID, fileName)
		if err != nil {
			return nil, errs.NewUpstreamError("文档转 PDF 失败", err)
		}
	}

	// 计算合同签署截止时间。不传 deadline_days 时用默认 365 天，与腾讯侧默认一致。
	deadlineDays := request.DeadlineDays
	if deadlineDays <= 0 {
		deadlineDays = coredict.SignFlowDefaultDeadlineDays
	}
	deadlineUnix := time.Now().AddDate(0, 0, deadlineDays).Unix()

	flowID, err := s.signPlatformRepository.CreateSignFlow(ctx, request.FlowName, fileID, approvers, deadlineUnix)
	if err != nil {
		return nil, errs.NewUpstreamError("发起合同失败", err)
	}

	signURLs, err := s.signPlatformRepository.GetSignURLsByFlowID(ctx, flowID)
	if err != nil {
		return nil, errs.NewUpstreamError("取签署链接失败", err)
	}

	approverURLs := s.buildSignFlowApproverURLs(signURLs)
	if len(approverURLs) == 0 {
		return nil, errs.NewUpstreamError("取签署链接失败", fmt.Errorf("平台未返回任何签署链接"))
	}

	return &dto.CreateSignFlowResponse{
		FlowID: flowID,
		// 链接有效期：腾讯固定 90 天，过期后需重新生成链接
		ExpireInSecond: coredict.SignFlowSignUrlExpireSecond,
		// 合同签署截止时间：到期未签完合同作废，这才是业务真实时限
		Deadline:     deadlineUnix,
		DeadlineDays: deadlineDays,
		SignURLs:     approverURLs,
	}, nil
}

// buildSignFlowApproverURLs 把 repository 的链接结果翻译成对外契约结构。
// 保持平台返回的顺序，上游可以按 index 或按 mobile 找到对应的人。
func (s *SignFlowService) buildSignFlowApproverURLs(signURLs []repository.SignPlatformSignURL) []dto.SignFlowApproverURL {
	approverURLs := make([]dto.SignFlowApproverURL, 0, len(signURLs))
	for _, signURL := range signURLs {
		approverURLs = append(approverURLs, dto.SignFlowApproverURL{
			Type:         signURL.ApproverType.Code(),
			Name:         signURL.Name,
			Mobile:       signURL.Mobile,
			SignURL:      signURL.SignURL,
			ErrorMessage: signURL.ErrorMessage,
		})
	}
	return approverURLs
}

// buildSignFlowApprovers 把对外契约里的签署方翻译成 repository 模型。
// 这里做三件事：类型编码翻译、is_self 回填本方企业信息、他方企业保留上游传入的标识。
func (s *SignFlowService) buildSignFlowApprovers(items []dto.SignFlowApproverItem) []repository.SignFlowApprover {
	approvers := make([]repository.SignFlowApprover, 0, len(items))
	for _, item := range items {
		approverType := coredict.SignFlowApproverTypeEnum(item.Type)
		approver := repository.SignFlowApprover{
			ApproverType: approverType,
			Name:         item.Name,
			Mobile:       item.Mobile,
			OrgName:      item.OrgName,
			OrgID:        item.OrgID,
			SignKeyword:  item.SignKeyword,
		}

		// 本方企业签署：企业名/企业标识/经办人标识全部取配置，不用上游传的值。
		if approverType == coredict.SignFlowApproverTypeEnumOrganization && item.IsSelf {
			approver.OrgName = s.option.SelfOrgName
			approver.OrgID = s.option.SelfOrgID
			approver.OperatorID = s.option.SelfOperatorID
		}
		approvers = append(approvers, approver)
	}
	return approvers
}
