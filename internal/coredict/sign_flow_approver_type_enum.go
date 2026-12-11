package coredict

// SignFlowApproverTypeEnum 是签署方类型。
// 这是对外 HTTP 契约里的数字编码，属于业务概念，与任何签署平台无关。
// 各平台自己的类型字符串由各自的 repository 实现负责翻译，不要放在这里。
type SignFlowApproverTypeEnum int64

const (
	SignFlowApproverTypeEnumOrganization SignFlowApproverTypeEnum = 0 // 企业签署方
	SignFlowApproverTypeEnumPerson       SignFlowApproverTypeEnum = 1 // 个人签署方
)

var signFlowApproverTypeEnumValues = []SignFlowApproverTypeEnum{
	SignFlowApproverTypeEnumOrganization,
	SignFlowApproverTypeEnumPerson,
}

// Code 返回枚举编码。
func (e SignFlowApproverTypeEnum) Code() int64 {
	return int64(e)
}

// IsValid 判断编码是否在已定义的枚举范围内。
func (e SignFlowApproverTypeEnum) IsValid() bool {
	for _, value := range signFlowApproverTypeEnumValues {
		if value == e {
			return true
		}
	}
	return false
}
