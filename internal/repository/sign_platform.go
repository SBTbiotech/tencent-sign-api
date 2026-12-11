package repository

import (
	"context"

	"gin-demo/internal/coredict"
)

// SignFlowApprover 是签署方的厂商中立模型。
// 刻意不使用任何 SDK 的签署方结构：SDK 类型一旦流进 service，换平台就得改全项目。
// 字段语义按「签署平台」抽象，不对应某一家厂商的字段名。
type SignFlowApprover struct {
	ApproverType coredict.SignFlowApproverTypeEnum
	Name         string
	Mobile       string
	OrgName      string // 企业签署方必填
	OrgID        string // 企业签署方必填，该企业在签署平台上的唯一标识
	OperatorID   string // 企业签署方必填，该企业经办人在签署平台上的唯一标识

	// SignKeyword 是该签署方签名控件的定位锚点（如「甲方」「乙方」）。
	// 为空时由实现层回落到全局默认关键字。
	SignKeyword string
}

// SignPlatformSignURL 是单个签署方的签署链接。
// ErrorMessage 非空表示该签署人的链接生成失败，此时 SignURL 为空。
// 平台侧支持「部分成功」：某个签署人失败不影响其他人拿到链接。
type SignPlatformSignURL struct {
	ApproverType coredict.SignFlowApproverTypeEnum
	Name         string
	Mobile       string
	SignURL      string
	ErrorMessage string
}

// SignPlatformRepository 是「签署平台」的访问接口。
// service 只依赖它，不依赖任何具体厂商的 SDK。
// 接第二家平台时：新增一个实现文件，实现下面四个方法，改 main.go 装配一行即可。
type SignPlatformRepository interface {
	// UploadDocumentFile 上传文档，返回平台侧的文件标识。
	UploadDocumentFile(ctx context.Context, fileName string, content []byte) (string, error)
	// ConvertDocumentToPDF 把非 PDF 文档转成 PDF，返回转换后的文件标识。
	ConvertDocumentToPDF(ctx context.Context, fileID, fileName string) (string, error)
	// CreateSignFlow 用 PDF 文件发起签署流程，返回平台侧的流程标识。
	// deadlineUnix 是合同签署截止时间（Unix 秒）。传 0 表示用平台默认值。
	CreateSignFlow(ctx context.Context, flowName, fileID string, approvers []SignFlowApprover, deadlineUnix int64) (string, error)
	// GetSignURLsByFlowID 为流程里每个签署方各生成一条签署链接。
	// 返回的切片与签署方一一对应；单个签署人失败时该元素的 ErrorMessage 非空，不中断其他人。
	GetSignURLsByFlowID(ctx context.Context, flowID string) ([]SignPlatformSignURL, error)
}
