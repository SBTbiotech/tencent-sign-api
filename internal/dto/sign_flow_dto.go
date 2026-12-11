package dto

// CreateSignFlowRequest 是 POST /api/sign-flows 的入参形状（params 字段反序列化后的结构）。
// 只服务于 HTTP 契约，不承载任何业务逻辑。
type CreateSignFlowRequest struct {
	FlowName  string                 `json:"flow_name"`
	Approvers []SignFlowApproverItem `json:"approvers"`

	// DeadlineDays 是合同签署截止天数，从当前时间起算。
	// 不传或传 0 时用默认值 365 天（与腾讯侧默认一致）。
	// 注意这与「签署链接有效期」是两回事：链接固定 90 天有效。
	DeadlineDays int `json:"deadline_days,omitempty"`
}

// SignFlowApproverItem 是单个签署方。
// Type 用 coredict.SignFlowApproverTypeEnum 的编码：0=企业，1=个人。
type SignFlowApproverItem struct {
	Type    int64  `json:"type"`
	Name    string `json:"name"`
	Mobile  string `json:"mobile"`
	OrgName string `json:"org_name"` // type=0 且 is_self=false 时必填
	OrgID   string `json:"org_id"`   // type=0 且 is_self=false 时必填，该企业在签署平台上的标识
	IsSelf  bool   `json:"is_self"`  // true=本方企业，企业名与标识取配置

	// SignKeyword 是该签署方在 PDF 里的签名锚点，例如「甲方」「乙方」。
	// 不传时回落到全局配置 ESS_SIGN_KEYWORD。
	//
	// 为什么需要它：签署控件按关键字定位时，关键字相同的所有位置都会被放上控件。
	// 若多个签署方共用一个关键字，一个人签完会把所有同名位置一起填上（串位）。
	// 每个签署方用各自的锚点，才能各签各的位置。
	SignKeyword string `json:"sign_keyword,omitempty"`
}

// CreateSignFlowResponse 是 POST /api/sign-flows 的出参形状。
type CreateSignFlowResponse struct {
	FlowID string `json:"flow_id"`

	// ExpireInSecond 是**签署链接**的有效期（秒），固定 90 天。
	// 过期后链接打不开，但合同本身可能仍然有效，需要重新生成链接。
	ExpireInSecond int64 `json:"expire_in_seconds"`

	// Deadline 是**合同签署截止时间**的 Unix 时间戳（秒）。
	// 到期未签完合同作废。这才是业务的真实时限。
	Deadline int64 `json:"deadline"`

	// DeadlineDays 是合同签署截止天数，回显实际生效的值。
	DeadlineDays int `json:"deadline_days"`

	SignURLs []SignFlowApproverURL `json:"sign_urls"`
}

// SignFlowApproverURL 是单个签署方的签署链接。
// 签署链接与签署人一一对应，不能混用，所以必须全员返回，由调用方自行分发。
// ErrorMessage 非空表示该签署人的链接生成失败，此时 SignURL 为空，其余人不受影响。
type SignFlowApproverURL struct {
	Type         int64  `json:"type"`
	Name         string `json:"name"`
	Mobile       string `json:"mobile"`
	SignURL      string `json:"sign_url"`
	ErrorMessage string `json:"error_message,omitempty"`
}
