package service

import (
	"context"
	"testing"
	"time"

	"gin-demo/internal/coredict"
	"gin-demo/internal/dto"
	"gin-demo/internal/repository"
)

// fakeSignPlatformRepository 是 repository.SignPlatformRepository 的假实现：不联网、不调腾讯、毫秒级跑完。
// 能这样写，就是分层最大的收益。
type fakeSignPlatformRepository struct {
	converted     bool
	usedFile      string
	flowName      string
	gotOrg        string
	gotOrgID      string
	gotOperatorID string
	approvers     []repository.SignFlowApprover
	partialFail   bool
	gotDeadline   int64
}

func (f *fakeSignPlatformRepository) UploadDocumentFile(ctx context.Context, fileName string, content []byte) (string, error) {
	return "FILE_RAW", nil
}

func (f *fakeSignPlatformRepository) ConvertDocumentToPDF(ctx context.Context, fileID, fileName string) (string, error) {
	f.converted = true
	return "FILE_PDF", nil
}

func (f *fakeSignPlatformRepository) CreateSignFlow(ctx context.Context, flowName, fileID string, approvers []repository.SignFlowApprover, deadlineUnix int64) (string, error) {
	f.flowName = flowName
	f.usedFile = fileID
	f.gotOrg = approvers[0].OrgName
	f.gotOrgID = approvers[0].OrgID
	f.gotOperatorID = approvers[0].OperatorID
	f.approvers = approvers
	f.gotDeadline = deadlineUnix
	return "FLOW_1", nil
}

func (f *fakeSignPlatformRepository) GetSignURLsByFlowID(ctx context.Context, flowID string) ([]repository.SignPlatformSignURL, error) {
	// 模拟平台返回：每个签署人一条链接，与 approvers 顺序一致。
	signURLs := make([]repository.SignPlatformSignURL, 0, len(f.approvers))
	for index, approver := range f.approvers {
		item := repository.SignPlatformSignURL{
			ApproverType: approver.ApproverType,
			Name:         approver.Name,
			Mobile:       approver.Mobile,
			SignURL:      "https://essurl.cn/" + approver.Mobile,
		}
		// 模拟部分失败：最后一个签署人生成失败，其他人不受影响。
		if f.partialFail && index == len(f.approvers)-1 {
			item.SignURL = ""
			item.ErrorMessage = "无此参与人"
		}
		signURLs = append(signURLs, item)
	}
	if len(signURLs) == 0 {
		signURLs = append(signURLs, repository.SignPlatformSignURL{
			ApproverType: coredict.SignFlowApproverTypeEnumPerson,
			SignURL:      "https://essurl.cn/xxx",
		})
	}
	return signURLs, nil
}

// newTestSignFlowService 用固定配置构造被测服务。
func newTestSignFlowService(fake *fakeSignPlatformRepository) *SignFlowService {
	return NewSignFlowService(fake, SignFlowServiceOption{
		SelfOrgName:    "示例科技有限公司",
		SelfOrgID:      "test_our_company_poc",
		SelfOperatorID: "test_our_company_poc_admin",
	})
}

// TestCreateSignFlow_DocxGoesThroughConvert 验证 docx 会走转换、is_self 回填本方企业信息。
func TestCreateSignFlow_DocxGoesThroughConvert(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	response, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
		Approvers: []dto.SignFlowApproverItem{{
			Type:   coredict.SignFlowApproverTypeEnumOrganization.Code(),
			Name:   "张三",
			Mobile: "13800000000",
			IsSelf: true,
		}},
	}, "付款单.docx", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if !fake.converted {
		t.Fatal("docx 应该走转换")
	}
	if fake.usedFile != "FILE_PDF" {
		t.Fatalf("应该用转换后的 fileId，实际 %s", fake.usedFile)
	}
	if fake.gotOrg != "示例科技有限公司" {
		t.Fatalf("is_self 应该回填本方企业名，实际 %s", fake.gotOrg)
	}
	if fake.gotOrgID != "test_our_company_poc" || fake.gotOperatorID != "test_our_company_poc_admin" {
		t.Fatalf("is_self 应该回填本方企业标识与经办人标识，实际 %s / %s", fake.gotOrgID, fake.gotOperatorID)
	}
	if response.FlowID != "FLOW_1" || len(response.SignURLs) == 0 || response.ExpireInSecond <= 0 {
		t.Fatalf("返回值没透传: %+v", response)
	}
}

// TestCreateSignFlow_PdfSkipsConvert 验证 pdf 不走转换。
func TestCreateSignFlow_PdfSkipsConvert(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	if _, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
		Approvers: []dto.SignFlowApproverItem{{
			Type:   coredict.SignFlowApproverTypeEnumPerson.Code(),
			Name:   "李四",
			Mobile: "13900000000",
		}},
	}, "付款单.pdf", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if fake.converted {
		t.Fatal("pdf 不应该走转换")
	}
	if fake.usedFile != "FILE_RAW" {
		t.Fatalf("应该用原始 fileId，实际 %s", fake.usedFile)
	}
}

// TestCreateSignFlow_EmptyApproversRejected 验证空签署人直接报错，不调上游。
func TestCreateSignFlow_EmptyApproversRejected(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	if _, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
	}, "付款单.pdf", []byte("x")); err == nil {
		t.Fatal("空 approvers 应该报错")
	}
	if fake.usedFile != "" {
		t.Fatal("空 approvers 不应该调用上传")
	}
}

// TestCreateSignFlow_OtherOrgKeepsOrgName 验证他方企业签署方保留上游传的 org_name / org_id，不被配置覆盖。
func TestCreateSignFlow_OtherOrgKeepsOrgName(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	if _, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
		Approvers: []dto.SignFlowApproverItem{{
			Type:    coredict.SignFlowApproverTypeEnumOrganization.Code(),
			Name:    "王五",
			Mobile:  "13700000000",
			OrgName: "他方示例有限公司",
			OrgID:   "other_org_open_id",
		}},
	}, "付款单.pdf", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if fake.gotOrg != "他方示例有限公司" {
		t.Fatalf("他方企业名不应该被配置覆盖，实际 %s", fake.gotOrg)
	}
	if fake.gotOrgID != "other_org_open_id" {
		t.Fatalf("他方企业标识应该透传上游传入的 org_id，实际 %s", fake.gotOrgID)
	}
	if fake.gotOperatorID != "" {
		t.Fatalf("他方企业不应该被回填本方经办人标识，实际 %s", fake.gotOperatorID)
	}
}

// TestCreateSignFlow_MultiApproversReturnAllURLs 多方签署时必须返回每个人的链接。
// 腾讯原文：「签署链接与签署人一一对应，仅限对应签署人本人打开，不同签署人的链接不能混用」。
// 只返回一条会让其他签署人打开时提示无权限。
func TestCreateSignFlow_MultiApproversReturnAllURLs(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	response, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
		Approvers: []dto.SignFlowApproverItem{
			{Type: coredict.SignFlowApproverTypeEnumOrganization.Code(), Name: "张三", Mobile: "13800000000", IsSelf: true},
			{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "李四", Mobile: "13900000000"},
			{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "王五", Mobile: "13700000000"},
		},
	}, "付款单.pdf", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	if len(response.SignURLs) != 3 {
		t.Fatalf("3 个签署方应该返回 3 条链接，实际 %d 条", len(response.SignURLs))
	}
	// 链接必须互不相同，不能混用。
	seen := map[string]bool{}
	for index, approverURL := range response.SignURLs {
		if approverURL.SignURL == "" {
			t.Fatalf("第 %d 个签署方的链接为空", index)
		}
		if seen[approverURL.SignURL] {
			t.Fatalf("链接重复: %s", approverURL.SignURL)
		}
		seen[approverURL.SignURL] = true
	}
	// 顺序必须与 approvers 一致，上游才能按 index 对应到人。
	if response.SignURLs[0].Name != "张三" || response.SignURLs[1].Name != "李四" || response.SignURLs[2].Name != "王五" {
		t.Fatalf("链接顺序应该与 approvers 一致，实际 %s / %s / %s",
			response.SignURLs[0].Name, response.SignURLs[1].Name, response.SignURLs[2].Name)
	}
}

// TestCreateSignFlow_PartialFailureKeepsOthers 某个签署人链接生成失败时，其他人仍要拿到链接。
func TestCreateSignFlow_PartialFailureKeepsOthers(t *testing.T) {
	fake := &fakeSignPlatformRepository{partialFail: true}
	signFlowService := newTestSignFlowService(fake)

	response, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
		Approvers: []dto.SignFlowApproverItem{
			{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "李四", Mobile: "13900000000"},
			{Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "王五", Mobile: "13700000000"},
		},
	}, "付款单.pdf", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if len(response.SignURLs) != 2 {
		t.Fatalf("应该返回 2 条记录（含失败项），实际 %d", len(response.SignURLs))
	}
	if response.SignURLs[1].ErrorMessage == "" {
		t.Fatal("第二个签署人应该带错误信息")
	}
	if response.SignURLs[0].SignURL == "" {
		t.Fatal("第一个签署人不应受第二个失败影响")
	}
}

// TestCreateSignFlow_DefaultDeadlineIs365Days 不传 deadline_days 时默认 365 天。
// 这与腾讯侧默认值一致：未设置 Deadline 时腾讯给创建后 365 天。
func TestCreateSignFlow_DefaultDeadlineIs365Days(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	before := time.Now().Unix()
	response, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName: "付款审批单",
		Approvers: []dto.SignFlowApproverItem{{
			Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "张三", Mobile: "13800000000",
		}},
	}, "付款单.pdf", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	if response.DeadlineDays != 365 {
		t.Fatalf("默认截止天数应为 365，实际 %d", response.DeadlineDays)
	}

	expected := before + 365*86400
	if diff := response.Deadline - expected; diff < -5 || diff > 5 {
		t.Fatalf("截止时间戳应约为当前+365天，期望约 %d，实际 %d", expected, response.Deadline)
	}

	// 传给 repository 的值应与响应一致
	if fake.gotDeadline != response.Deadline {
		t.Fatalf("传给 repository 的 deadline 应与响应一致，%d != %d", fake.gotDeadline, response.Deadline)
	}

	// 链接有效期与合同截止时间必须是两个不同的值
	if response.ExpireInSecond == response.Deadline {
		t.Fatal("链接有效期和合同截止时间不应混为一谈")
	}
}

// TestCreateSignFlow_CustomDeadlineDays 自定义截止天数要生效。
func TestCreateSignFlow_CustomDeadlineDays(t *testing.T) {
	fake := &fakeSignPlatformRepository{}
	signFlowService := newTestSignFlowService(fake)

	before := time.Now().Unix()
	response, err := signFlowService.CreateSignFlow(context.Background(), dto.CreateSignFlowRequest{
		FlowName:     "付款审批单",
		DeadlineDays: 30,
		Approvers: []dto.SignFlowApproverItem{{
			Type: coredict.SignFlowApproverTypeEnumPerson.Code(), Name: "张三", Mobile: "13800000000",
		}},
	}, "付款单.pdf", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	if response.DeadlineDays != 30 {
		t.Fatalf("截止天数应为 30，实际 %d", response.DeadlineDays)
	}

	expected := before + 30*86400
	if diff := response.Deadline - expected; diff < -5 || diff > 5 {
		t.Fatalf("截止时间戳应约为当前+30天，期望约 %d，实际 %d", expected, response.Deadline)
	}
}
