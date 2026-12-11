package coredict

// 签署流程涉及两个不同的时间概念，不要混用：
//
//  1. 签署链接有效期（SignFlowSignUrlExpireSecond）
//     腾讯 CreateSignUrls 返回的 SignUrl 固定 90 天有效，过期后链接打不开。
//
//  2. 合同签署截止时间（Deadline）
//     合同本身的有效期。未设置时腾讯默认给创建后 365 天，到期未签完合同作废。
//
// 常见误解：把 90 天当成合同期限。实际 90 天后链接失效但合同仍有效，
// 只是需要重新调接口生成新链接。

// SignFlowSignUrlExpireSecond 是签署链接的有效期：90 天（腾讯固定，不可配置）。
const SignFlowSignUrlExpireSecond int64 = 7776000

// SignFlowDefaultDeadlineDays 是合同签署截止时间的默认天数。
// 腾讯侧未传 Deadline 时默认 365 天，这里保持一致。
const SignFlowDefaultDeadlineDays = 365
