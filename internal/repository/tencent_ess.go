package repository

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gin-demo/internal/config"
	"gin-demo/internal/coredict"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	essbasic "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/essbasic/v20210526"
)

type tencentEssRepository struct {
	apiClient  *essbasic.Client // 普通 API 域名
	fileClient *essbasic.Client // 上传专用域名，只有 UploadFiles 走它
	cfg        config.Config
}

// NewSignPlatformRepository 返回接口而不是具体类型，调用方拿不到 SDK 句柄，也就绕不过这一层。
func NewSignPlatformRepository(cfg config.Config) (SignPlatformRepository, error) {
	apiClient, err := newTencentEssClient(cfg.SecretID, cfg.SecretKey, cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	// 官方 demo：UploadFiles 必须走 file 域名，不能用 ess 域名
	fileClient, err := newTencentEssClient(cfg.SecretID, cfg.SecretKey, cfg.FileEndpoint)
	if err != nil {
		return nil, err
	}
	return &tencentEssRepository{apiClient: apiClient, fileClient: fileClient, cfg: cfg}, nil
}

// newTencentEssClient 构造 SDK 客户端。region 必须传空字符串，第三方应用集成不接受 region。
func newTencentEssClient(secretID, secretKey, endpoint string) (*essbasic.Client, error) {
	credential := common.NewCredential(secretID, secretKey)
	clientProfile := profile.NewClientProfile()
	clientProfile.HttpProfile.Endpoint = endpoint
	clientProfile.HttpProfile.Scheme = "HTTPS"
	return essbasic.NewClient(credential, "", clientProfile)
}

// buildAgent 组装渠道应用上下文：AppId + 子客企业 OpenId + 子客经办人 OpenId。
func (r *tencentEssRepository) buildAgent() *essbasic.Agent {
	operatorOpenID := r.cfg.ProxyOperatorOpenID
	return &essbasic.Agent{
		AppId:                   common.StringPtr(r.cfg.AppID),
		ProxyOrganizationOpenId: common.StringPtr(r.cfg.ProxyOrganizationOpenID),
		ProxyOperator:           &essbasic.UserInfo{OpenId: &operatorOpenID},
	}
}

// UploadDocumentFile 上传文档到 file 域名，BusinessType 固定 DOCUMENT（用于发起合同）。
func (r *tencentEssRepository) UploadDocumentFile(ctx context.Context, fileName string, content []byte) (string, error) {
	request := essbasic.NewUploadFilesRequest()
	request.Agent = r.buildAgent()
	request.BusinessType = common.StringPtr("DOCUMENT")
	request.FileInfos = []*essbasic.UploadFile{{
		FileName: common.StringPtr(fileName),
		FileBody: common.StringPtr(base64.StdEncoding.EncodeToString(content)),
	}}

	response, err := r.fileClient.UploadFilesWithContext(ctx, request)
	if err != nil {
		return "", err
	}
	if response == nil || response.Response == nil || len(response.Response.FileIds) == 0 {
		return "", fmt.Errorf("UploadFiles 未返回 FileId")
	}
	return *response.Response.FileIds[0], nil
}

// ConvertDocumentToPDF 创建转换任务并轮询到完成，返回转换后的 FileId。
func (r *tencentEssRepository) ConvertDocumentToPDF(ctx context.Context, fileID, fileName string) (string, error) {
	resourceType := strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")

	createRequest := essbasic.NewChannelCreateConvertTaskApiRequest()
	createRequest.Agent = r.buildAgent()
	createRequest.ResourceType = common.StringPtr(resourceType)
	createRequest.ResourceName = common.StringPtr(fileName)
	createRequest.ResourceId = common.StringPtr(fileID)

	createResponse, err := r.apiClient.ChannelCreateConvertTaskApiWithContext(ctx, createRequest)
	if err != nil {
		return "", err
	}
	if createResponse == nil || createResponse.Response == nil || createResponse.Response.TaskId == nil {
		return "", fmt.Errorf("ChannelCreateConvertTaskApi 未返回 TaskId")
	}
	taskID := *createResponse.Response.TaskId

	// TaskStatus: 0 已提交 / 4 转换中 / 8 完成 / -2 -6 -13 失败
	for pollIndex := 0; pollIndex < 30; pollIndex++ {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("转换任务被取消, taskId=%s: %w", taskID, ctx.Err())
		case <-time.After(2 * time.Second):
		}

		queryRequest := essbasic.NewChannelGetTaskResultApiRequest()
		queryRequest.Agent = r.buildAgent()
		queryRequest.TaskId = common.StringPtr(taskID)

		queryResponse, err := r.apiClient.ChannelGetTaskResultApiWithContext(ctx, queryRequest)
		if err != nil {
			return "", err
		}
		if queryResponse == nil || queryResponse.Response == nil || queryResponse.Response.TaskStatus == nil {
			continue
		}

		switch *queryResponse.Response.TaskStatus {
		case 8:
			if queryResponse.Response.ResourceId == nil {
				return "", fmt.Errorf("转换完成但未返回 ResourceId, taskId=%s", taskID)
			}
			return *queryResponse.Response.ResourceId, nil
		case -2, -6, -13:
			message := ""
			if queryResponse.Response.TaskMessage != nil {
				message = *queryResponse.Response.TaskMessage
			}
			return "", fmt.Errorf("转换失败: %s", message)
		}
	}
	return "", fmt.Errorf("转换超时, taskId=%s", taskID)
}

// CreateSignFlow 用 PDF 文件发起签署流程。每个签署人都会带上签署控件，否则打开页面无处可签。
func (r *tencentEssRepository) CreateSignFlow(ctx context.Context, flowName, fileID string, approvers []SignFlowApprover, deadlineUnix int64) (string, error) {
	flowApprovers := make([]*essbasic.FlowApproverInfo, 0, len(approvers))
	for _, approver := range approvers {
		flowApproverInfo, err := r.buildFlowApproverInfo(approver)
		if err != nil {
			return "", err
		}
		flowApprovers = append(flowApprovers, flowApproverInfo)
	}

	request := essbasic.NewChannelCreateFlowByFilesRequest()
	request.Agent = r.buildAgent()
	request.FlowName = common.StringPtr(flowName)
	request.FileIds = []*string{common.StringPtr(fileID)}
	request.FlowApprovers = flowApprovers
	request.Unordered = common.BoolPtr(false) // false = 有序签署，按数组顺序签
	// Deadline 是合同签署截止时间。不传时腾讯默认给创建后 365 天。
	// 注意这与签署链接的 90 天有效期是两回事。
	if deadlineUnix > 0 {
		request.Deadline = common.Int64Ptr(deadlineUnix)
	}

	response, err := r.apiClient.ChannelCreateFlowByFilesWithContext(ctx, request)
	if err != nil {
		return "", err
	}
	if response == nil || response.Response == nil || response.Response.FlowId == nil {
		return "", fmt.Errorf("ChannelCreateFlowByFiles 未返回 FlowId")
	}
	return *response.Response.FlowId, nil
}

// stringPtrOrNil 空字符串返回 nil，避免把 "" 序列化进请求体。
// 腾讯侧不区分「未传」与「传空串」的业务语义，显式空串会被当成真实空值处理。
func stringPtrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return common.StringPtr(value)
}

// convertTencentApproverTypeToEnum 把腾讯返回的签署方类型字符串反解成业务枚举。
// 只用于回填响应里的 type 字段，识别不了的一律按个人处理（腾讯只会返回这两个值）。
func convertTencentApproverTypeToEnum(approverType *string) coredict.SignFlowApproverTypeEnum {
	if approverType != nil && *approverType == "ORGANIZATION" {
		return coredict.SignFlowApproverTypeEnumOrganization
	}
	return coredict.SignFlowApproverTypeEnumPerson
}

// convertApproverTypeToTencent 把业务枚举翻译成腾讯的签署方类型字符串。
// 这是腾讯这一家的实现细节，所以放在这里而不是 coredict：
// 换签署平台时，新平台的实现文件自己写一份翻译，coredict 一行都不用动。
// 非法编码直接报错，不做静默兜底——否则企业签署方可能被当成个人签署方发出去。
func convertApproverTypeToTencent(approverType coredict.SignFlowApproverTypeEnum) (string, error) {
	switch approverType {
	case coredict.SignFlowApproverTypeEnumOrganization:
		return "ORGANIZATION", nil
	case coredict.SignFlowApproverTypeEnumPerson:
		return "PERSON", nil
	}
	return "", fmt.Errorf("未知的签署方类型编码: %d", approverType.Code())
}

// buildFlowApproverInfo 把一个业务签署方翻译成 SDK 结构，并按关键字定位挂上签署控件。
// 关键字定位的好处：控件位置跟着文档走，不依赖 PDF 页尺寸，模板里写「签署处」即可。
func (r *tencentEssRepository) buildFlowApproverInfo(approver SignFlowApprover) (*essbasic.FlowApproverInfo, error) {
	approverType, err := convertApproverTypeToTencent(approver.ApproverType)
	if err != nil {
		return nil, err
	}

	flowApproverInfo := &essbasic.FlowApproverInfo{
		ApproverType: common.StringPtr(approverType),
		Name:         common.StringPtr(approver.Name),
		Mobile:       common.StringPtr(approver.Mobile),
	}

	// 个人签署方只需要手写签名控件；企业签署方需要印章控件（该子客企业必须已有印章）。
	signComponentType := "SIGN_SIGNATURE"
	if approver.ApproverType == coredict.SignFlowApproverTypeEnumOrganization {
		flowApproverInfo.OrganizationName = stringPtrOrNil(approver.OrgName)
		flowApproverInfo.OrganizationOpenId = stringPtrOrNil(approver.OrgID)
		flowApproverInfo.OpenId = stringPtrOrNil(approver.OperatorID)
		signComponentType = "SIGN_SEAL"
	}

	// 签名锚点：优先用该签署方自己的关键字，没传才回落到全局配置。
	// 多个签署方共用同一关键字会导致串位——一个人签完把所有同名位置都填上。
	signKeyword := approver.SignKeyword
	if signKeyword == "" {
		signKeyword = r.cfg.SignKeyword
	}

	signComponents := make([]*essbasic.Component, 0, 2)
	signComponents = append(signComponents, buildKeywordComponent(signKeyword, signComponentType, r.cfg.KeywordLocation))
	if r.cfg.DateKeyword != "" {
		signComponents = append(signComponents, buildKeywordComponent(r.cfg.DateKeyword, "SIGN_DATE", r.cfg.KeywordLocation))
	}
	flowApproverInfo.SignComponents = signComponents

	return flowApproverInfo, nil
}

// buildKeywordComponent 构造关键字定位控件。
//
// 三个必须注意的点（腾讯文档 Component 结构 + ChannelCreateFlowByFiles 示例）：
//  1. GenerateMode 必须显式传 "KEYWORD"。它默认是 NORMAL（绝对定位），
//     不传的话 ComponentId 会被当成控件 ID 而不是关键字，控件会落到页面左下角。
//  2. ComponentWidth / ComponentHeight 在关键字方式下也要传，控件尺寸不会自动推断。
//  3. 关键字用 ^...^ 包裹做整词匹配。腾讯文档：
//     传 "^甲方签署^" 只在「前后不能有其他字符」的位置匹配；
//     传 "甲方签署" 则每个出现该关键字的位置都会放控件——多签署方场景会串位。
//  4. RelativeLocation 指定控件相对关键字的位置。不传则位置未定义，
//     可能压在关键字上导致签名盖住正文。官方金融方案示例用 "Right"（正右方）。
//
// 参考：腾讯官方「金融 · 买卖合同 · 文件发起方案」
// https://qian.tencent.com/developers/partnerSolution/finance_sales_contract_sign_byfile
func buildKeywordComponent(keyword, componentType, relativeLocation string) *essbasic.Component {
	// 整词匹配：要求关键字前后无其他字符。这样每个签署方只会命中自己的锚点，
	// 不会因为 PDF 里有多个相似文字而串位。
	// 注意：模板里的锚点必须独立成词（如「甲方」单独一行），不能嵌在句子里。
	componentID := "^" + keyword + "^"
	generateMode := "KEYWORD"
	if relativeLocation == "" {
		relativeLocation = "Right"
	}
	componentWidth := 112.0
	componentHeight := 40.0
	return &essbasic.Component{
		ComponentId:      &componentID,
		ComponentType:    &componentType,
		GenerateMode:     &generateMode,
		RelativeLocation: &relativeLocation,
		ComponentWidth:   &componentWidth,
		ComponentHeight:  &componentHeight,
	}
}

// GetSignURLsByFlowID 调用 CreateSignUrls 为流程里每个签署方各生成一条签署链接。
//
// 关键约束（腾讯文档 CreateSignUrls 注意事项第 5 条）：
// 「签署链接与签署人一一对应，仅限对应签署人本人打开，不同签署人的链接不能混用」。
// 所以这里必须把每一条都返回，不能只取第一条——否则其他签署人打开会提示无权限。
//
// GenerateType=ALL 会为所有签署方各生成一条，但「不包括授权签署的签署方」。
// 响应里的 ErrorMessages 与 SignUrlInfos 下标一一对应，官方设计允许部分成功。
func (r *tencentEssRepository) GetSignURLsByFlowID(ctx context.Context, flowID string) ([]SignPlatformSignURL, error) {
	request := essbasic.NewCreateSignUrlsRequest()
	request.Agent = r.buildAgent()
	request.FlowIds = []*string{common.StringPtr(flowID)}
	request.GenerateType = common.StringPtr("ALL")
	request.Endpoint = common.StringPtr(r.resolveSignUrlEndpoint())

	response, err := r.apiClient.CreateSignUrlsWithContext(ctx, request)
	if err != nil {
		return nil, err
	}
	if response == nil || response.Response == nil {
		return nil, fmt.Errorf("CreateSignUrls 未返回响应")
	}
	if len(response.Response.SignUrlInfos) == 0 {
		return nil, fmt.Errorf("CreateSignUrls 未返回任何签署链接")
	}

	signURLs := make([]SignPlatformSignURL, 0, len(response.Response.SignUrlInfos))
	for index, signURLInfo := range response.Response.SignUrlInfos {
		if signURLInfo == nil {
			continue
		}
		item := SignPlatformSignURL{}

		if signURLInfo.SignUrl != nil {
			item.SignURL = *signURLInfo.SignUrl
		}
		if signURLInfo.Name != nil {
			item.Name = *signURLInfo.Name
		}
		if signURLInfo.Mobile != nil {
			item.Mobile = *signURLInfo.Mobile
		}
		item.ApproverType = convertTencentApproverTypeToEnum(signURLInfo.ApproverType)

		// ErrorMessages 与 SignUrlInfos 同序，取出对应位置的错误说明。
		if index < len(response.Response.ErrorMessages) && response.Response.ErrorMessages[index] != nil {
			item.ErrorMessage = *response.Response.ErrorMessages[index]
		}
		signURLs = append(signURLs, item)
	}

	if len(signURLs) == 0 {
		return nil, fmt.Errorf("CreateSignUrls 返回的签署链接全部为空")
	}
	return signURLs, nil
}

// resolveSignUrlEndpoint 把配置里的 LinkType 翻译成腾讯的 Endpoint 枚举。
// h5 = 长链（H5 跳小程序）；mini = 短链（小程序内跳转）。
func (r *tencentEssRepository) resolveSignUrlEndpoint() string {
	if r.cfg.LinkType == "mini" {
		return "WEIXINAPP"
	}
	return "LONGURL2WEIXINAPP"
}
