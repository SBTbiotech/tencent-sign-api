# gin-demo

电子签接口服务。把一份文档（.docx / .pdf 等）上传到腾讯电子签，发起签署流程，返回每个签署人的签署链接。

## 解决什么问题

财务合同审批需要签字。本服务把「上传文档 → 发起签署 → 拿到链接」这一套流程封装成一个 HTTP 接口，业务系统调用它就能拿到签署链接，签署人在微信里打开链接完成实名和签名。

本服务不直接面向最终用户，只对接业务系统。

## 接口

完整接口定义见 [openapi.json](./openapi.json)，可直接导入 Apifox / Postman。

### 创建签署流程

```
POST /api/sign-flows
Content-Type: multipart/form-data
```

**请求参数**

| 参数 | 类型 | 说明 |
|---|---|---|
| `file` | 文件 | 文档本体。图片（png/jpg/jpeg）上限 8MB，PDF/Word/Excel 等其他格式上限 60MB |
| `params` | 字符串 | JSON，结构见下 |

```json
{
  "flow_name": "付款审批单_2026_12",
  "approvers": [
    { "type": 0, "name": "张三", "mobile": "13800000000", "is_self": true },
    { "type": 1, "name": "李四", "mobile": "13900000000" }
  ]
}
```

`approvers` 字段说明：

| 字段 | 说明 |
|---|---|
| `type` | `0` 企业签署方，`1` 个人签署方 |
| `name` | 签署人真实姓名 |
| `mobile` | 手机号 |
| `org_name` | 企业全称，`type=0` 且非本方企业时必填 |
| `org_id` | 企业平台标识，`type=0` 且非本方企业时必填 |
| `is_self` | `true` 表示本方企业，企业信息取服务配置 |
| `sign_keyword` | 该签署方的签名锚点，如「甲方」「乙方」。不传则用服务端默认值 |

`params` 顶层还支持 `deadline_days`（合同签署截止天数，不传默认 365）。

数组顺序即签署顺序。`flow_name` 最多 200 字符，只能中文、字母、数字、下划线。

**多个签署方必须用不同的 `sign_keyword`。** 签名控件按关键字定位，关键字相同的所有位置都会被放上控件——若两方共用「签署处」，一个人签完会把两处一起填上。

**同一份合同里手机号不能重复。** 腾讯按手机号识别签署人身份，重复会被法规限制拒绝。服务端会提前校验并返回 400。

**响应**

```json
{
  "code": 0,
  "message": "成功",
  "data": {
    "flow_id": "yDI1LUUckp64...",
    "expire_in_seconds": 7776000,
    "deadline": 1796865472,
    "deadline_days": 365,
    "sign_urls": [
      { "type": 0, "name": "张三", "mobile": "13800000000", "sign_url": "https://res.ess.tencent.cn/..." },
      { "type": 1, "name": "李四", "mobile": "13900000000", "sign_url": "https://res.ess.tencent.cn/..." }
    ]
  }
}
```

`code` 为 0 表示成功，非 0 时 `message` 给出原因，`data` 为 `null`。

**两个时间概念要分清：**

| 字段 | 含义 | 值 |
|---|---|---|
| `expire_in_seconds` | **签署链接**有效期 | 固定 90 天（腾讯侧不可配） |
| `deadline` / `deadline_days` | **合同**签署截止时间 | 默认 365 天，可通过 `deadline_days` 指定 |

90 天后链接打不开，但合同可能仍然有效——此时重新调接口生成新链接即可。合同到期未签完才会作废。

每个签署人一条链接，需分发给对应的人——签署链接绑定签署人身份，不能混用。若某个签署人链接生成失败，该条 `sign_url` 为空、`error_message` 有值，其余人不受影响。

## 运行

复制环境变量模板并填入真实值：

```powershell
Copy-Item .env.example .env
```

然后编辑 `.env`，至少填上 `ESS_SECRET_ID` / `ESS_SECRET_KEY` / `ESS_APP_ID` / `ESS_ORG_OPEN_ID` / `ESS_OPERATOR_OPEN_ID` / `ESS_ORG_NAME` 六项。

启动：

```powershell
go run ./cmd/server
```

默认监听 `:8080`。

配置优先级：**环境变量 > `.env` 文件 > 代码默认值**。线上部署直接注入环境变量即可，不需要 `.env` 文件。

> `.env` 含密钥，已在 `.gitignore` 中忽略，不要提交。

### 环境变量

| 变量 | 说明 | 默认值 |
|---|---|---|
| `ESS_SECRET_ID` | API 密钥 ID（CAM 控制台获取） | — |
| `ESS_SECRET_KEY` | API 密钥（CAM 控制台获取） | — |
| `ESS_APP_ID` | 渠道应用号 | — |
| `ESS_ORG_OPEN_ID` | 本方企业标识 | `test_our_company_poc` |
| `ESS_OPERATOR_OPEN_ID` | 本方经办人标识 | `test_our_company_poc_admin` |
| `ESS_ORG_NAME` | 本方企业全称 | `我的企业测试` |
| `ESS_ENDPOINT` | 接口域名 | `essbasic.test.ess.tencent.cn` |
| `ESS_FILE_ENDPOINT` | 文件域名 | `file.test.ess.tencent.cn` |
| `ESS_SIGN_KEYWORD` | 签名控件关键字 | `签署处` |
| `ESS_DATE_KEYWORD` | 日期控件关键字 | `签署日期` |
| `ESS_KEYWORD_LOCATION` | 控件相对关键字位置 | `Right` |

默认值指向腾讯测试环境。留空的变量会回落到默认值。

## 项目结构

```
.
├── .env.example                环境变量模板
├── cmd/server/main.go          入口，依赖装配
├── internal/
│   ├── config/                 环境变量
│   ├── coredict/               枚举与常量
│   ├── dto/                    HTTP 契约
│   ├── router/                 路由
│   ├── middleware/             trace id、panic 兜底
│   ├── controller/             请求解析与参数校验
│   ├── service/                业务编排
│   ├── repository/             腾讯电子签调用
│   └── pkg/                    统一响应体、业务错误
├── testdata/                   测试文档
│   ├── test_contract_2parties.pdf   两方签署（锚点：甲方/乙方）
│   ├── test_contract_cn.pdf         单方签署（锚点：签署处/签署日期）
│   └── test_signature_area.pdf      英文锚点 SIGN HERE
├── docs/                       设计记录
└── openapi.json                接口定义
```

依赖方向单向：`controller → service → repository`。腾讯 SDK 只出现在 `repository/tencent_ess.go`，业务层不依赖具体厂商。

## 开发

```powershell
go build ./...
go vet ./...
go test ./...
gofmt -l .
```

### 本地调试

启动服务后，用 `testdata` 里的文档发一次请求：

```powershell
curl.exe -X POST http://127.0.0.1:8080/api/sign-flows `
  -F "file=@testdata/test_contract_2parties.pdf" `
  -F "params={\"flow_name\":\"测试_001\",\"approvers\":[{\"type\":1,\"name\":\"张三\",\"mobile\":\"13800138000\",\"sign_keyword\":\"甲方\"}]}"
```

> 会消耗腾讯侧合同额度，每成功发起一次扣一份。

## 实现说明

**签名位置**：不在代码里写死坐标，而是用关键字定位。文档模板里写上锚点文字，签名控件就出现在对应位置，换模板不用改代码。

每个签署方通过 `sign_keyword` 指定自己的锚点（如「甲方」「乙方」）。服务端用 `^...^` 做整词匹配，要求锚点在 PDF 里独立成词、前后无其他字符。

> 为什么必须区分锚点：腾讯的关键字定位规则是「每个出现该关键字的位置都放控件」。若两方共用同一关键字，一个人签完会把所有同名位置一起填上。这是实测踩到的问题。

**文档转换**：非 PDF 文档会先调腾讯的转换接口转成 PDF，再发起签署。

**签署通知**：发起合同时腾讯会向签署人手机号发短信提醒（实测可收到）。我们没设 `NotifyType`，走腾讯默认的短信通知。业务系统拿到签署链接后也可以自己再通知一次。

## TODO

- [ ] **取消签署流程**：`DELETE /api/sign-flows/{flowId}`，调 `ChannelCancelFlow` 回收合同额度。测试期经常建错合同，优先级最高
- [ ] **查询签署流程**：`GET /api/sign-flows/{flowId}`，用 `DescribeFlowDetailInfo` 查当前状态
- [ ] **幂等落库**：创建合同会消耗额度，当前超时重试会重复创建
- [ ] **数据库选型**：MySQL 或 PostgreSQL，表结构草案见 `docs/DRAFT-数据库设计.md`
- [ ] **回调接口**：接收签署完成通知，需腾讯侧提供回调地址和验签密钥
- [ ] **下载归档**：`DescribeResourceUrlsByFlows` 获取签署后的合同，需先开通对应能力
- [ ] **生产切换**：改域名、轮换密钥

## 已知限制

- 仅支持单文件发起
- 签署链接固定 90 天有效，与合同签署截止时间（`deadline`）是两个独立概念
- 关键字定位依赖 PDF 文本层，扫描件（图片型 PDF）无法识别
- 锚点需在 PDF 里独立成词（前后无其他字符），因为服务端用 `^...^` 做整词匹配
- 同一份合同的签署人手机号不能重复
- 目前没有取消/查询接口，建错合同只能去腾讯控制台处理
