package coredict

// CommonResponseCodeEnum 是接口统一返回体里的业务状态码。
// 0 表示成功；4xxxx 表示调用方参数问题；5xxxx 表示服务端或上游问题。
type CommonResponseCodeEnum int

const (
	CommonResponseCodeEnumSuccess        CommonResponseCodeEnum = 0
	CommonResponseCodeEnumInvalidParam   CommonResponseCodeEnum = 40001
	CommonResponseCodeEnumFileTooLarge   CommonResponseCodeEnum = 40002
	CommonResponseCodeEnumInternalError  CommonResponseCodeEnum = 50001
	CommonResponseCodeEnumUpstreamFailed CommonResponseCodeEnum = 50201
)

var commonResponseCodeEnumDesc = map[CommonResponseCodeEnum]string{
	CommonResponseCodeEnumSuccess:        "成功",
	CommonResponseCodeEnumInvalidParam:   "参数错误",
	CommonResponseCodeEnumFileTooLarge:   "文件超过大小限制",
	CommonResponseCodeEnumInternalError:  "服务内部错误",
	CommonResponseCodeEnumUpstreamFailed: "签署平台调用失败",
}

// Code 返回枚举编码，便于前端与后端解析。
func (e CommonResponseCodeEnum) Code() int {
	return int(e)
}

// Desc 返回枚举描述，便于直接展示。
func (e CommonResponseCodeEnum) Desc() string {
	if desc, ok := commonResponseCodeEnumDesc[e]; ok {
		return desc
	}
	return "未知状态码"
}
