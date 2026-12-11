# gin-demo

电子签接口服务。上传一份文档，发起腾讯电子签的签署流程，返回每个签署人的签署链接。

## 解决什么问题

财务合同审批需要签字。传统流程是打印、签字、扫描、回传，慢且难追溯。

本服务把「上传文档 → 发起签署 → 拿到链接」封装成一个 HTTP 接口。业务系统调用它拿到签署链接，签署人在微信里打开链接完成实名和手写签名。

本服务不直接面向最终用户，只对接业务系统。

## 快速开始

### 1. 准备环境变量

```powershell
Copy-Item .env.example .env
```

编辑 `.env`，填入六项必填：

```ini
ESS_SECRET_ID=你的密钥ID
ESS_SECRET_KEY=你的密钥
ESS_APP_ID=你的渠道应用号
ESS_ORG_OPEN_ID=你的企业标识
ESS_OPERATOR_OPEN_ID=你的经办人标识
ESS_ORG_NAME=你的企业全称
```

密钥在腾讯云 CAM 控制台获取：https://console.cloud.tencent.com/cam/capi

其余配置有默认值，指向腾讯测试环境，可以直接用。

### 2. 启动

```powershell
go run ./cmd/server
```

默认监听 `:8080`。

### 3. 调用

```powershell
curl.exe -X POST http://127.0.0.1:8080/api/sign-flows `
  -F "file=@testdata/test_contract_2parties.pdf" `
  -F "params={\"flow_name\":\"测试_001\",\"approvers\":[{\"type\":1,\"name\":\"张三\",\"mobile\":\"13800138000\",\"sign_keyword\":\"甲方\"}]}"
```

返回：

```json
{
  "code": 0,
  "message": "成功",
  "data": {
    "flow_id": "yDI1LUUckp64...",
    "expire_in_seconds": 7776000,
    "deadline": 1799572607,
    "deadline_days": 30,
    "sign_urls": [
      {
        "type": 1,
        "name": "张三",
        "mobile": "13800138000",
        "sign_url": "https://res.ess.tencent.cn/..."
      }
    ]
  }
}
```

把 `sign_url` 发给对应的人，用手机微信打开即可签署。

> ⚠️ 每成功发起一次会消耗腾讯侧一份合同额度。

## 接口说明

完整定义见 [openapi.json](./openapi.json)，可导入 Apifox / Postman 调试。

### POST /api/sign-flows

创建签署流程。`multipart/form-data`，两个参数：

| 参数 | 类型 | 说明 |
|---|---|---|
| `file` | 文件 | 文档本体。图片（png/jpg/jpeg）上限 8MB，其他格式上限 60MB |
| `params` | 字符串 | JSON 字符串，结构见下 |

`params` 内容：

```json
{
  "flow_name": "付款审批单_2026_12",
  "deadline_days": 30,
  "approvers": [
    { "type": 1, "name": "张三", "mobile": "13800138000", "sign_keyword": "甲方" },
    { "type": 1, "name": "李四", "mobile": "13900139000", "sign_keyword": "乙方" }
  ]
}
```

**顶层字段**

| 字段 | 必填 | 说明 |
|---|---|---|
| `flow_name` | 是 | 合同名称。≤200 字符，只能中文、字母、数字、下划线 |
| `approvers` | 是 | 签署方列表，1~50 个。**数组顺序即签署顺序** |
| `deadline_days` | 否 | 合同签署截止天数，默认 365 |

**签署方字段**

| 字段 | 必填 | 说明 |
|---|---|---|
| `type` | 是 | `0` 企业签署方，`1` 个人签署方 |
| `name` | 是 | 真实姓名，腾讯要做实名核验 |
| `mobile` | 是 | 手机号，**同一份合同不能重复** |
| `org_name` | 条件 | 企业全称，`type=0` 且非本方企业时必填 |
| `org_id` | 条件 | 企业平台标识，`type=0` 且非本方企业时必填 |
| `is_self` | 否 | `true` 表示本方企业，企业信息取服务配置 |
| `sign_keyword` | 否 | 签名锚点，如「甲方」「乙方」。不传用服务端默认值 |

### 两个时间概念

| 字段 | 含义 | 值 |
|---|---|---|
| `expire_in_seconds` | 签署链接有效期 | 固定 90 天 |
| `deadline` / `deadline_days` | 合同签署截止时间 | 默认 365 天，可指定 |

90 天后链接打不开，但合同仍有效，重新调接口生成新链接即可。合同到期未签完才作废。

### 常见错误

| HTTP | code | 场景 |
|---|---|---|
| 400 | 40001 | 参数不合法（合同名、签署人、截止天数等） |
| 400 | 40002 | 文件超限 |
| 500 | 50001 | 服务内部错误 |
| 502 | 50201 | 腾讯侧调用失败，`message` 里有原始错误 |

## 签名位置怎么定

不在代码里写死坐标，而是用**关键字定位**。

文档模板里写上锚点文字，签名控件就出现在对应位置。换模板不用改代码。

```
付款方    甲方      ← 张三的签名框出现在「甲方」右侧
收款方    乙方      ← 李四的签名框出现在「乙方」右侧
签署日期            ← 日期自动填充
```

**模板要求**：

- 锚点必须**独立成词**（前后不能有其他字符），写成「甲方」而不是「甲方（付款方）」
- 锚点必须是 PDF 文本层，扫描件（图片里的字）识别不了

**多个签署方必须用不同的 `sign_keyword`。** 腾讯的规则是「每个出现该关键字的位置都放控件」，共用同一关键字会导致一个人签完把所有同名位置一起填上。

## 环境变量

| 变量 | 说明 | 默认值 |
|---|---|---|
| `ESS_SECRET_ID` | API 密钥 ID | — |
| `ESS_SECRET_KEY` | API 密钥 | — |
| `ESS_APP_ID` | 渠道应用号 | — |
| `ESS_ORG_OPEN_ID` | 本方企业标识 | `test_our_company_poc` |
| `ESS_OPERATOR_OPEN_ID` | 本方经办人标识 | `test_our_company_poc_admin` |
| `ESS_ORG_NAME` | 本方企业全称 | `我的企业测试` |
| `ESS_ENDPOINT` | 接口域名 | `essbasic.test.ess.tencent.cn` |
| `ESS_FILE_ENDPOINT` | 文件域名 | `file.test.ess.tencent.cn` |
| `ESS_SIGN_KEYWORD` | 默认签名锚点 | `签署处` |
| `ESS_DATE_KEYWORD` | 日期锚点，留空不加日期控件 | `签署日期` |
| `ESS_KEYWORD_LOCATION` | 控件相对锚点位置 | `Right` |

优先级：**环境变量 > `.env` 文件 > 代码默认值**。线上部署直接注入环境变量即可。

`ESS_KEYWORD_LOCATION` 可选：`Middle` / `Below` / `Right` / `LowerRight` / `UpperRight`。

## 项目结构

```
.
├── .env.example                    环境变量模板
├── cmd/server/main.go              入口，依赖装配
├── internal/
│   ├── config/                     环境变量
│   ├── coredict/                   枚举与常量
│   ├── dto/                        HTTP 契约
│   ├── router/                     路由
│   ├── middleware/                 trace id、panic 兜底
│   ├── controller/                 请求解析与参数校验
│   ├── service/                    业务编排
│   ├── repository/                 腾讯电子签调用
│   └── pkg/                        统一响应体、业务错误
├── testdata/                       测试文档
└── openapi.json                    接口定义
```

依赖方向单向：`controller → service → repository`。

腾讯 SDK 只出现在 `repository/tencent_ess.go`，业务层不依赖具体厂商。要接第二家签署平台，新增一个实现 `SignPlatformRepository` 接口的文件即可。

## 开发

```powershell
go build ./...
go vet ./...
go test ./...
gofmt -l .
```

## 测试文档

`testdata/` 里有三份：

| 文件 | 锚点 | 用途 |
|---|---|---|
| `test_contract_2parties.pdf` | 甲方 / 乙方 / 签署日期 | 两方签署 |
| `test_contract_cn.pdf` | 签署处 ×2 / 签署日期 | 单方签署 |
| `test_signature_area.pdf` | SIGN HERE | 英文锚点 |

## TODO

- [ ] 取消签署流程 `DELETE /api/sign-flows/{flowId}`，回收合同额度
- [ ] 查询签署流程 `GET /api/sign-flows/{flowId}`
- [ ] 幂等落库，防止超时重试重复创建合同
- [ ] 数据库选型（MySQL / PostgreSQL）
- [ ] 回调接口，接收签署完成通知
- [ ] 下载归档，获取签署后的合同
- [ ] 生产环境切换（域名、密钥轮换）

## 已知限制

- 仅支持单文件发起
- 目前只有创建接口，没有取消和查询
- 关键字定位依赖 PDF 文本层
- 同一份合同的签署人手机号不能重复
