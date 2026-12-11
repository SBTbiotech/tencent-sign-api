package controller

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"gin-demo/internal/coredict"
	"gin-demo/internal/dto"
)

// TestValidateSignFlowName 覆盖腾讯 FlowName 的三条硬约束：非空、≤200 字符、字符集。
func TestValidateSignFlowName(t *testing.T) {
	cases := []struct {
		name     string
		flowName string
		wantErr  bool
		wantWord string
	}{
		{"正常中文", "付款审批单", false, ""},
		{"中文加数字下划线", "付款审批单_2026_12", false, ""},
		{"纯英文", "PaymentApproval", false, ""},
		{"空名称", "", true, "必填"},
		{"含中划线", "付款审批单-2026-12", true, "非法字符"},
		{"含全角括号", "付款审批单（12月）", true, "非法字符"},
		{"含井号", "付款单#1", true, "非法字符"},
		{"含空格", "付款 审批单", true, "非法字符"},
		{"刚好200字符", strings.Repeat("合", 200), false, ""},
		{"201字符超限", strings.Repeat("合", 201), true, "不能超过"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			message := validateSignFlowName(testCase.flowName)
			if testCase.wantErr {
				if message == "" {
					t.Fatalf("期望报错，实际通过：%q", testCase.flowName)
				}
				if !strings.Contains(message, testCase.wantWord) {
					t.Fatalf("期望错误信息含 %q，实际 %q", testCase.wantWord, message)
				}
				return
			}
			if message != "" {
				t.Fatalf("期望通过，实际报错：%s", message)
			}
		})
	}
}

// TestValidateSignFlowName_CountsRunesNotBytes 200 字符是「字符数」不是「字节数」。
// 一个汉字 3 字节，若按字节算，67 个汉字就会被误判超限。
func TestValidateSignFlowName_CountsRunesNotBytes(t *testing.T) {
	flowName := strings.Repeat("合", 100) // 100 字符 / 300 字节
	if message := validateSignFlowName(flowName); message != "" {
		t.Fatalf("100 个汉字不应该超限，实际报错：%s", message)
	}
}

// TestValidateSignFlowApprovers_CountLimit 签署方数量上限 50。
func TestValidateSignFlowApprovers_CountLimit(t *testing.T) {
	buildApprovers := func(count int) []dto.SignFlowApproverItem {
		items := make([]dto.SignFlowApproverItem, 0, count)
		for index := 0; index < count; index++ {
			// 手机号必须各不相同，否则会先被重复校验拦下，测不到数量上限
			items = append(items, dto.SignFlowApproverItem{
				Type:   coredict.SignFlowApproverTypeEnumPerson.Code(),
				Name:   "签署人" + strconv.Itoa(index),
				Mobile: fmt.Sprintf("1380013%04d", index),
			})
		}
		return items
	}

	if message := validateSignFlowApprovers(buildApprovers(50)); message != "" {
		t.Fatalf("50 个签署方应该通过，实际报错：%s", message)
	}
	if message := validateSignFlowApprovers(buildApprovers(51)); !strings.Contains(message, "最多") {
		t.Fatalf("51 个签署方应该报超限，实际：%q", message)
	}
}

// TestValidateSignFlowApprovers_RequiredFields 逐项必填校验。
func TestValidateSignFlowApprovers_RequiredFields(t *testing.T) {
	cases := []struct {
		name     string
		items    []dto.SignFlowApproverItem
		wantWord string
	}{
		{"空列表", nil, "必填"},
		{"type 非法", []dto.SignFlowApproverItem{{Type: 9, Name: "x", Mobile: "138"}}, "type 只能是"},
		{"缺 name", []dto.SignFlowApproverItem{{Type: 1, Mobile: "138"}}, "name 必填"},
		{"缺 mobile", []dto.SignFlowApproverItem{{Type: 1, Name: "x"}}, "mobile 必填"},
		{"他方企业缺 org_name", []dto.SignFlowApproverItem{{Type: 0, Name: "x", Mobile: "138"}}, "org_name 必填"},
		{"他方企业缺 org_id", []dto.SignFlowApproverItem{{Type: 0, Name: "x", Mobile: "138", OrgName: "他方"}}, "org_id 必填"},
		{"本方企业不需要 org 字段", []dto.SignFlowApproverItem{{Type: 0, Name: "x", Mobile: "138", IsSelf: true}}, ""},
		{"个人不需要 org 字段", []dto.SignFlowApproverItem{{Type: 1, Name: "x", Mobile: "138"}}, ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			message := validateSignFlowApprovers(testCase.items)
			if testCase.wantWord == "" {
				if message != "" {
					t.Fatalf("期望通过，实际报错：%s", message)
				}
				return
			}
			if !strings.Contains(message, testCase.wantWord) {
				t.Fatalf("期望错误信息含 %q，实际 %q", testCase.wantWord, message)
			}
		})
	}
}

// TestValidateSignFlowFileSize 腾讯 UploadFiles 对文件大小分两档限制：
// 图片（png/jpg/jpeg）≤ 8MB，其他格式 ≤ 60MB。
func TestValidateSignFlowFileSize(t *testing.T) {
	const (
		mb       int64 = 1 << 20
		imageMax       = 8 * mb
		docMax         = 60 * mb
	)

	cases := []struct {
		name     string
		fileName string
		size     int64
		wantErr  bool
	}{
		{"小图片通过", "seal.png", 5 * mb, false},
		{"图片刚好 8MB 通过", "seal.png", imageMax, false},
		{"图片超 8MB 报错", "seal.png", imageMax + 1, true},
		{"jpg 同样受 8MB 限制", "photo.jpg", imageMax + 1, true},
		{"jpeg 同样受 8MB 限制", "photo.jpeg", imageMax + 1, true},
		{"图片大写后缀也识别", "SEAL.PNG", imageMax + 1, true},
		{"PDF 走 60MB 档", "contract.pdf", 50 * mb, false},
		{"PDF 刚好 60MB 通过", "contract.pdf", docMax, false},
		{"PDF 超 60MB 报错", "contract.pdf", docMax + 1, true},
		{"docx 走 60MB 档", "contract.docx", 50 * mb, false},
		{"xlsx 走 60MB 档", "sheet.xlsx", 50 * mb, false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			message := validateSignFlowFileSize(testCase.fileName, testCase.size)
			if testCase.wantErr {
				if message == "" {
					t.Fatalf("期望报错，实际通过：%s %d 字节", testCase.fileName, testCase.size)
				}
				return
			}
			if message != "" {
				t.Fatalf("期望通过，实际报错：%s", message)
			}
		})
	}
}

// TestValidateSignFlowApprovers_DuplicateMobile 同一份合同的签署人手机号不能重复。
// 腾讯实测报错：「根据法规限制，同一份合同中的个人签署人不能重复」。
// 不提前拦截的话，这个错误会变成 502，看起来像服务故障。
func TestValidateSignFlowApprovers_DuplicateMobile(t *testing.T) {
	items := []dto.SignFlowApproverItem{
		{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "张三", Mobile: "13800138000", SignKeyword: "甲方"},
		{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "李四", Mobile: "13800138000", SignKeyword: "乙方"},
	}

	message := validateSignFlowApprovers(items)
	if message == "" {
		t.Fatal("重复手机号应该报错")
	}
	if !strings.Contains(message, "重复") {
		t.Fatalf("错误信息应说明重复，实际 %q", message)
	}
	// 应指出具体是哪两个下标
	if !strings.Contains(message, "approvers[1]") || !strings.Contains(message, "approvers[0]") {
		t.Fatalf("错误信息应指出重复的下标，实际 %q", message)
	}
}

// TestValidateSignFlowApprovers_DistinctMobile 不同手机号正常通过。
func TestValidateSignFlowApprovers_DistinctMobile(t *testing.T) {
	items := []dto.SignFlowApproverItem{
		{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "张三", Mobile: "13800138000", SignKeyword: "甲方"},
		{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "李四", Mobile: "13900139000", SignKeyword: "乙方"},
	}

	if message := validateSignFlowApprovers(items); message != "" {
		t.Fatalf("不同手机号应该通过，实际报错：%s", message)
	}
}

// TestValidateSignFlowApprovers_DuplicateOrgID 同一企业的签署方不能重复。
func TestValidateSignFlowApprovers_DuplicateOrgID(t *testing.T) {
	items := []dto.SignFlowApproverItem{
		{Type: coredict.SignFlowApproverTypeEnumOrganization.Code(), Name: "张三", Mobile: "13800138000", OrgName: "甲方公司", OrgID: "org_a"},
		{Type: coredict.SignFlowApproverTypeEnumOrganization.Code(), Name: "李四", Mobile: "13900139000", OrgName: "甲方公司", OrgID: "org_a"},
	}

	message := validateSignFlowApprovers(items)
	if message == "" {
		t.Fatal("重复企业标识应该报错")
	}
	if !strings.Contains(message, "org_id") {
		t.Fatalf("错误信息应提到 org_id，实际 %q", message)
	}
}

// TestValidateSignFlowApprovers_SingleApproverOK 单个签署人正常通过（用于验证锚点）。
func TestValidateSignFlowApprovers_SingleApproverOK(t *testing.T) {
	items := []dto.SignFlowApproverItem{
		{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "张三", Mobile: "13800138000", SignKeyword: "甲方"},
	}

	if message := validateSignFlowApprovers(items); message != "" {
		t.Fatalf("单个签署人应该通过，实际报错：%s", message)
	}
}

// TestValidateSignFlowDeadlineDays 合同签署截止天数校验。
// 0 表示用默认值（365 天），合法；负数和非理性大值拦截。
func TestValidateSignFlowDeadlineDays(t *testing.T) {
	cases := []struct {
		name        string
		deadlineDay int
		wantErr     bool
	}{
		{"不传（0）用默认值", 0, false},
		{"1 天", 1, false},
		{"30 天", 30, false},
		{"365 天（默认值）", 365, false},
		{"3650 天（上限）", 3650, false},
		{"负数", -1, true},
		{"超过上限", 3651, true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			message := validateSignFlowDeadlineDays(testCase.deadlineDay)
			if testCase.wantErr {
				if message == "" {
					t.Fatalf("期望报错，实际通过：%d", testCase.deadlineDay)
				}
				return
			}
			if message != "" {
				t.Fatalf("期望通过，实际报错：%s", message)
			}
		})
	}
}
