package main

import (
	"testing"
)

func TestSendEmail(t *testing.T) {
	// 1. 加载配置
	if err := loadConfig(); err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	// 2. 测试邮件发送
	to := []string{"meethigher@qq.com"}
	subject := "SMTP单元测试邮件"
	htmlBody := "<p>这是一封SMTP单元测试邮件</p>"

	t.Logf("开始测试邮件发送...")
	t.Logf("  收件人: %v", to)
	t.Logf("  主题: %s", subject)
	t.Logf("  SMTP主机: %s", config.Mail.Host)
	t.Logf("  SMTP端口: %d", config.Mail.Port)
	t.Logf("  SSL: %v", config.Mail.SSL)

	if err := sendEmail(to, subject, htmlBody); err != nil {
		t.Fatalf("邮件发送失败: %v", err)
	}

	t.Log("邮件发送成功！")
}
