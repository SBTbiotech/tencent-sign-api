package controller

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"gin-demo/internal/coredict"
	"gin-demo/internal/dto"
)

// 腾讯侧对签署流程的硬性约束，超限会返回参数错误。
// 在这里提前拦截，避免把「输入不合法」错报成 502（看起来像腾讯挂了）。
const (
	// maxSignFlowNameLength 是合同名称的最大字符数（腾讯文档：长度不能超过200）。
	maxSignFlowNameLength = 200
	// maxSignFlowApproverCount 是签署方数量上限（腾讯文档：最多可支持50个参与方）。
	maxSignFlowApproverCount = 50
	// maxImageFileSize 是图片类型文档的上限（腾讯文档 UploadFiles：图片 png/jpg/jpeg ≤ 8M）。
	maxImageFileSize int64 = 8 << 20
	// maxDocumentFileSize 是其他格式文档的上限（腾讯文档 UploadFiles：PDF/word/excel 等 ≤ 60M）。
	maxDocumentFileSize int64 = 60 << 20
	// maxSignFlowDeadlineDays 是合同签署截止天数上限。
	// 腾讯默认 365 天，这里允许到 3650 天（10 年）以覆盖长期框架合同。
	maxSignFlowDeadlineDays = 3650
)

// validateSignFlowName 校验合同名称，返回空字符串表示通过。
// 腾讯约束：不能超过 200 个字符，只能由中文、字母、数字和下划线组成。
func validateSignFlowName(flowName string) string {
	if flowName == "" {
		return "flow_name 必填"
	}
	if length := len([]rune(flowName)); length > maxSignFlowNameLength {
		return "flow_name 不能超过 " + strconv.Itoa(maxSignFlowNameLength) + " 个字符，当前 " + strconv.Itoa(length)
	}
	for _, char := range flowName {
		if isAllowedSignFlowNameChar(char) {
			continue
		}
		return "flow_name 只能由中文、字母、数字和下划线组成，含非法字符: " + string(char)
	}
	return ""
}

// isAllowedSignFlowNameChar 判断单个字符是否在腾讯允许的字符集内。
func isAllowedSignFlowNameChar(char rune) bool {
	if char == '_' {
		return true
	}
	if unicode.Is(unicode.Han, char) {
		return true
	}
	return unicode.IsLetter(char) || unicode.IsDigit(char)
}

// validateSignFlowApprovers 校验签署方列表，返回空字符串表示通过。
// 除逐个校验必填项外，还要挡住「超过 50 个」这种整表约束。
func validateSignFlowApprovers(items []dto.SignFlowApproverItem) string {
	if len(items) == 0 {
		return "approvers 必填"
	}
	if len(items) > maxSignFlowApproverCount {
		return "approvers 最多 " + strconv.Itoa(maxSignFlowApproverCount) + " 个签署方，当前 " + strconv.Itoa(len(items))
	}

	for index, item := range items {
		approverType := coredict.SignFlowApproverTypeEnum(item.Type)
		if !approverType.IsValid() {
			return "approvers[" + strconv.Itoa(index) + "].type 只能是 0（企业）或 1（个人）"
		}
		if item.Name == "" {
			return "approvers[" + strconv.Itoa(index) + "].name 必填"
		}
		if item.Mobile == "" {
			return "approvers[" + strconv.Itoa(index) + "].mobile 必填"
		}
		if approverType == coredict.SignFlowApproverTypeEnumOrganization && !item.IsSelf {
			if item.OrgName == "" {
				return "approvers[" + strconv.Itoa(index) + "] 是他方企业签署方，org_name 必填"
			}
			if item.OrgID == "" {
				return "approvers[" + strconv.Itoa(index) + "] 是他方企业签署方，org_id 必填"
			}
		}
	}

	return validateSignFlowApproverUnique(items)
}

// validateSignFlowApproverUnique 校验签署人没有重复。
//
// 腾讯侧限制（实测报错）：
// 「根据法规限制，同一份合同中的个人签署人不能重复」
// 重复时腾讯返回 InvalidParameter.ParamError，被我们包成 502，看起来像服务故障。
// 在这里提前拦截，返回 400 和明确提示。
//
// 判定口径：
//   - 手机号是腾讯识别签署人身份的依据，同一份合同里不能重复
//   - 企业签署方额外用 org_id 区分（不同企业的经办人可能是同一个手机号）
func validateSignFlowApproverUnique(items []dto.SignFlowApproverItem) string {
	seenMobile := make(map[string]int, len(items))
	seenOrgID := make(map[string]int, len(items))

	for index, item := range items {
		if previousIndex, exists := seenMobile[item.Mobile]; exists {
			return "approvers[" + strconv.Itoa(index) + "].mobile 与 approvers[" +
				strconv.Itoa(previousIndex) + "] 重复，同一份合同的签署人不能重复"
		}
		seenMobile[item.Mobile] = index

		// 企业签署方按 org_id 再查一次：同一企业的经办人不能重复出现
		approverType := coredict.SignFlowApproverTypeEnum(item.Type)
		if approverType == coredict.SignFlowApproverTypeEnumOrganization && item.OrgID != "" {
			if previousIndex, exists := seenOrgID[item.OrgID]; exists {
				return "approvers[" + strconv.Itoa(index) + "].org_id 与 approvers[" +
					strconv.Itoa(previousIndex) + "] 重复，同一企业的签署方不能重复"
			}
			seenOrgID[item.OrgID] = index
		}
	}
	return ""
}

// validateSignFlowDeadlineDays 校验合同签署截止天数。
// 不传（0）表示用默认值，合法。负数或超上限拦截。
func validateSignFlowDeadlineDays(deadlineDays int) string {
	if deadlineDays < 0 {
		return "deadline_days 不能为负数"
	}
	if deadlineDays > maxSignFlowDeadlineDays {
		return "deadline_days 不能超过 " + strconv.Itoa(maxSignFlowDeadlineDays) + " 天，当前 " + strconv.Itoa(deadlineDays)
	}
	return ""
}

// validateSignFlowFileSize 按文件类型校验大小。
// 腾讯官方 UploadFiles 限制分两档：图片（png/jpg/jpeg）≤ 8MB，其他格式 ≤ 60MB。
// 统一按 60MB 放行会让大图片漏到腾讯侧，返回的参数错误会被包成 502。
func validateSignFlowFileSize(fileName string, size int64) string {
	limit := maxDocumentFileSize
	limitText := "60MB"
	if isImageFileName(fileName) {
		limit = maxImageFileSize
		limitText = "8MB"
	}
	if size > limit {
		return "图片文件不能超过 " + limitText + "（当前文件: " + fileName + "）"
	}
	return ""
}

// isImageFileName 判断是否腾讯认定的图片格式（png/jpg/jpeg）。
func isImageFileName(fileName string) bool {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}
