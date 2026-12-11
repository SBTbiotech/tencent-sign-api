package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config 只放配置值，不含任何行为。
// 字段与环境变量一一对应，默认值全部指向腾讯电子签测试环境，不要改成生产。
type Config struct {
	SecretID                string // ESS_SECRET_ID
	SecretKey               string // ESS_SECRET_KEY
	AppID                   string // ESS_APP_ID            渠道应用号 AppId
	ProxyOrganizationOpenID string // ESS_ORG_OPEN_ID       本方（子客）企业 OpenId
	ProxyOperatorOpenID     string // ESS_OPERATOR_OPEN_ID  本方经办人员工 OpenId
	OrgName                 string // ESS_ORG_NAME          本方企业营业执照全称
	Endpoint                string // ESS_ENDPOINT          默认 essbasic.test.ess.tencent.cn
	FileEndpoint            string // ESS_FILE_ENDPOINT     默认 file.test.ess.tencent.cn
	LinkType                string // ESS_LINK_TYPE         h5 | mini，默认 h5
	SignKeyword             string // ESS_SIGN_KEYWORD      PDF 里签名控件的关键字，默认「签署处」
	DateKeyword             string // ESS_DATE_KEYWORD      PDF 里签署日期控件的关键字，默认「签署日期」
	KeywordLocation         string // ESS_KEYWORD_LOCATION  控件相对关键字的位置：Middle/Below/Right/LowerRight/UpperRight，默认 Right
}

// Load 读取配置。优先用 .env 文件（如果存在），再用环境变量，最后用默认值。
// 环境变量优先级高于 .env：线上部署时直接注入环境变量，不会被仓库里的 .env 覆盖。
func Load() Config {
	loadDotEnv()
	return Config{
		SecretID:                getEnv("ESS_SECRET_ID", "AKIDxxxxxxxxxxxxxxxxxxxx"),
		SecretKey:               getEnv("ESS_SECRET_KEY", "xxxxxxxxxxxxxxxxxxxxxxxx"),
		AppID:                   getEnv("ESS_APP_ID", "yDxxxxxxxxxxxxxxxxxxxxxxxx"),
		ProxyOrganizationOpenID: getEnv("ESS_ORG_OPEN_ID", "test_our_company_poc"),
		ProxyOperatorOpenID:     getEnv("ESS_OPERATOR_OPEN_ID", "test_our_company_poc_admin"),
		OrgName:                 getEnv("ESS_ORG_NAME", "我的企业测试"),
		Endpoint:                getEnv("ESS_ENDPOINT", "essbasic.test.ess.tencent.cn"),
		FileEndpoint:            getEnv("ESS_FILE_ENDPOINT", "file.test.ess.tencent.cn"),
		LinkType:                getEnv("ESS_LINK_TYPE", "h5"),
		SignKeyword:             getEnv("ESS_SIGN_KEYWORD", "签署处"),
		DateKeyword:             getEnv("ESS_DATE_KEYWORD", "签署日期"),
		KeywordLocation:         getEnv("ESS_KEYWORD_LOCATION", "Right"),
	}
}

// loadDotEnv 尝试加载工作目录下的 .env 文件。
// 文件不存在是正常情况（比如线上部署），静默跳过；文件存在但格式错误才记录日志。
// 注意 godotenv.Load 不会覆盖已存在的环境变量，所以环境变量优先级天然更高。
func loadDotEnv() {
	if err := godotenv.Load(); err != nil {
		// 只有「文件存在但读不了/解析失败」才值得提醒，文件不存在是常态
		if !os.IsNotExist(err) {
			log.Printf("读取 .env 失败（已忽略，继续用环境变量）: %v", err)
		}
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
