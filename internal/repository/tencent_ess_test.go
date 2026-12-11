package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"gin-demo/internal/config"
	"gin-demo/internal/coredict"
)

// newTestTencentEssRepository 只用来测纯函数式翻译逻辑，不建 SDK 客户端、不联网。
func newTestTencentEssRepository() *tencentEssRepository {
	return &tencentEssRepository{cfg: config.Config{
		SignKeyword: "签署处",
		DateKeyword: "签署日期",
	}}
}

// TestConvertApproverTypeToTencent 验证业务编码到腾讯字符串的翻译，非法编码必须报错。
func TestConvertApproverTypeToTencent(t *testing.T) {
	cases := []struct {
		name     string
		approver coredict.SignFlowApproverTypeEnum
		wantType string
		wantErr  bool
	}{
		{"企业签署方", coredict.SignFlowApproverTypeEnumOrganization, "ORGANIZATION", false},
		{"个人签署方", coredict.SignFlowApproverTypeEnumPerson, "PERSON", false},
		{"非法编码 9", coredict.SignFlowApproverTypeEnum(9), "", true},
		{"非法编码 -1", coredict.SignFlowApproverTypeEnum(-1), "", true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gotType, err := convertApproverTypeToTencent(testCase.approver)
			if testCase.wantErr {
				if err == nil {
					t.Fatalf("非法编码 %d 应该报错，实际翻译成 %q", testCase.approver.Code(), gotType)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应该报错: %v", err)
			}
			if gotType != testCase.wantType {
				t.Fatalf("期望 %q，实际 %q", testCase.wantType, gotType)
			}
		})
	}
}

// TestBuildFlowApproverInfo_PersonHasNoOrgFields 个人签署方不能带任何企业字段。
func TestBuildFlowApproverInfo_PersonHasNoOrgFields(t *testing.T) {
	essRepository := newTestTencentEssRepository()
	info, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnumPerson,
		Name:         "李四",
		Mobile:       "13900000000",
	})
	if err != nil {
		t.Fatal(err)
	}

	if info.OrganizationName != nil || info.OrganizationOpenId != nil || info.OpenId != nil {
		t.Fatal("个人签署方不应该带企业字段")
	}
	if info.ApproverType == nil || *info.ApproverType != "PERSON" {
		t.Fatal("个人签署方类型应该是 PERSON")
	}
}

// TestBuildFlowApproverInfo_EmptyOrgIDSerializesAsNil 空标识不能序列化成 ""。
// 显式空串会被腾讯当成真实空值处理，而不是「未传」。
func TestBuildFlowApproverInfo_EmptyOrgIDSerializesAsNil(t *testing.T) {
	essRepository := newTestTencentEssRepository()
	info, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnumOrganization,
		Name:         "王五",
		Mobile:       "13700000000",
		OrgName:      "他方示例有限公司",
		OrgID:        "",
	})
	if err != nil {
		t.Fatal(err)
	}

	payload, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	if strings.Contains(text, "OrganizationOpenId") {
		t.Fatalf("空标识不应该出现在请求体里，实际 %s", text)
	}
	if strings.Contains(text, "\"OpenId\"") {
		t.Fatalf("空经办人标识不应该出现在请求体里，实际 %s", text)
	}
}

// TestBuildFlowApproverInfo_OrganizationCarriesIDs 企业签署方标识要如实带上。
func TestBuildFlowApproverInfo_OrganizationCarriesIDs(t *testing.T) {
	essRepository := newTestTencentEssRepository()
	info, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnumOrganization,
		Name:         "张三",
		Mobile:       "13800000000",
		OrgName:      "示例科技有限公司",
		OrgID:        "test_our_company_poc",
		OperatorID:   "test_our_company_poc_admin",
	})
	if err != nil {
		t.Fatal(err)
	}

	if info.OrganizationOpenId == nil || *info.OrganizationOpenId != "test_our_company_poc" {
		t.Fatal("企业标识应该透传")
	}
	if info.OpenId == nil || *info.OpenId != "test_our_company_poc_admin" {
		t.Fatal("经办人标识应该透传")
	}
}

// TestBuildFlowApproverInfo_InvalidTypeRejected 非法签署方类型必须报错，不能静默兜底成个人。
func TestBuildFlowApproverInfo_InvalidTypeRejected(t *testing.T) {
	essRepository := newTestTencentEssRepository()
	_, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnum(9),
		Name:         "赵六",
		Mobile:       "13600000000",
	})
	if err == nil {
		t.Fatal("非法签署方类型应该报错")
	}
}

// TestBuildKeywordComponent_SerializesWithGenerateMode 关键字控件必须带 GenerateMode=KEYWORD。
// 这是踩过的坑：不传 GenerateMode 时腾讯按默认 NORMAL（绝对定位）处理，
// ComponentId 被当成控件 ID，坐标全 0，控件会落到页面左下角。
func TestBuildKeywordComponent_SerializesWithGenerateMode(t *testing.T) {
	component := buildKeywordComponent("签署处", "SIGN_SIGNATURE", "Right")

	payload, err := json.Marshal(component)
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)

	if !strings.Contains(text, "\"GenerateMode\":\"KEYWORD\"") {
		t.Fatalf("必须显式传 GenerateMode=KEYWORD，实际 %s", text)
	}
	if !strings.Contains(text, "\"ComponentId\":\"^签署处^\"") {
		t.Fatalf("ComponentId 应该是带 ^ 包裹的关键字，实际 %s", text)
	}
	// 关键字定位不该带坐标和页码。
	if strings.Contains(text, "ComponentPosX") || strings.Contains(text, "ComponentPosY") {
		t.Fatalf("关键字定位不应该带坐标，实际 %s", text)
	}
	if strings.Contains(text, "ComponentPage") {
		t.Fatalf("关键字定位不应该带页码，实际 %s", text)
	}
	// 宽高必须给，关键字方式下不会自动推断。
	if !strings.Contains(text, "ComponentWidth") || !strings.Contains(text, "ComponentHeight") {
		t.Fatalf("关键字定位必须带宽高，实际 %s", text)
	}
}

// TestBuildKeywordComponent_ExactWordMatching 关键字必须用 ^...^ 包裹做整词匹配。
// 不带 ^ 时，PDF 里每个出现该关键字的位置都会放控件——多签署方场景会串位
// （一个人签完把所有同名位置一起填上）。这是实测踩到的问题。
func TestBuildKeywordComponent_ExactWordMatching(t *testing.T) {
	component := buildKeywordComponent("甲方", "SIGN_SIGNATURE", "Right")
	if component.ComponentId == nil {
		t.Fatal("ComponentId 不能为空")
	}
	if *component.ComponentId != "^甲方^" {
		t.Fatalf("关键字应该被 ^ 包裹做整词匹配，实际 %q", *component.ComponentId)
	}
}

// TestBuildKeywordComponent_RelativeLocation 控件相对位置要正确传递，空值时兜底 Right。
func TestBuildKeywordComponent_RelativeLocation(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
	}{
		{"显式指定 Below", "Below", "Below"},
		{"显式指定 Middle", "Middle", "Middle"},
		{"空值兜底 Right", "", "Right"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			component := buildKeywordComponent("签署处", "SIGN_SIGNATURE", testCase.input)
			if component.RelativeLocation == nil {
				t.Fatal("RelativeLocation 不能为空")
			}
			if *component.RelativeLocation != testCase.expected {
				t.Fatalf("期望 %q，实际 %q", testCase.expected, *component.RelativeLocation)
			}
		})
	}
}

// TestBuildFlowApproverInfo_UsesOwnSignKeyword 每个签署方用自己的签名锚点。
// 这是修复串位问题的核心：若两个签署方共用一个关键字，
// 腾讯会在所有同名位置放控件，一个人签完把所有位置一起填上。
func TestBuildFlowApproverInfo_UsesOwnSignKeyword(t *testing.T) {
	essRepository := newTestTencentEssRepository()

	jiafang, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnumPerson,
		Name:         "张三",
		Mobile:       "13800000000",
		SignKeyword:  "甲方",
	})
	if err != nil {
		t.Fatal(err)
	}
	yifang, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnumPerson,
		Name:         "李四",
		Mobile:       "13900000000",
		SignKeyword:  "乙方",
	})
	if err != nil {
		t.Fatal(err)
	}

	jiaID := *jiafang.SignComponents[0].ComponentId
	yiID := *yifang.SignComponents[0].ComponentId

	if jiaID != "^甲方^" {
		t.Fatalf("甲方锚点应为 ^甲方^，实际 %q", jiaID)
	}
	if yiID != "^乙方^" {
		t.Fatalf("乙方锚点应为 ^乙方^，实际 %q", yiID)
	}
	if jiaID == yiID {
		t.Fatal("两个签署方不应该共用同一个锚点，否则会串位")
	}
}

// TestBuildFlowApproverInfo_FallsBackToGlobalKeyword 没传 sign_keyword 时回落到全局配置。
func TestBuildFlowApproverInfo_FallsBackToGlobalKeyword(t *testing.T) {
	essRepository := newTestTencentEssRepository()

	info, err := essRepository.buildFlowApproverInfo(SignFlowApprover{
		ApproverType: coredict.SignFlowApproverTypeEnumPerson,
		Name:         "张三",
		Mobile:       "13800000000",
		// SignKeyword 留空
	})
	if err != nil {
		t.Fatal(err)
	}

	// newTestTencentEssRepository 里 cfg.SignKeyword = "签署处"
	if got := *info.SignComponents[0].ComponentId; got != "^签署处^" {
		t.Fatalf("没传 sign_keyword 时应回落到全局配置 ^签署处^，实际 %q", got)
	}
}
