//go:build unit

package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildVerifyCodeEmailBody_EscapesSiteName(t *testing.T) {
	svc := &EmailService{}

	t.Run("escapes_script_injection", func(t *testing.T) {
		body := svc.buildVerifyCodeEmailBody("123456", `</h1><script>alert(1)</script><h1>`)

		assert.NotContains(t, body, "<script>")
		assert.Contains(t, body, "&lt;script&gt;")
	})

	t.Run("escapes_html_entities", func(t *testing.T) {
		body := svc.buildVerifyCodeEmailBody("123456", `A&B<C>"D`)

		assert.Contains(t, body, "A&amp;B&lt;C&gt;&#34;D")
	})

	t.Run("normal_site_name_unchanged", func(t *testing.T) {
		body := svc.buildVerifyCodeEmailBody("654321", "My Site")

		assert.Contains(t, body, "<h1>My Site</h1>")
		assert.Contains(t, body, "654321")
	})
}

func TestBuildPasswordResetCodeEmail_EscapesSiteName(t *testing.T) {
	svc := &EmailService{}

	t.Run("escapes_html_tags_in_site_name", func(t *testing.T) {
		_, body := svc.buildPasswordResetCodeEmail("123456", `</h1><img src=x onerror=alert(1)>`, "en")

		assert.NotContains(t, body, "<img src=x")
		assert.True(t, strings.Contains(body, "&lt;img"))
		assert.Contains(t, body, "123456")
		assert.NotContains(t, body, "href=")
	})

	t.Run("escapes_html_entities", func(t *testing.T) {
		_, body := svc.buildPasswordResetCodeEmail("123456", `A&B<C>`, "zh")

		assert.Contains(t, body, "A&amp;B&lt;C&gt;")
		assert.Contains(t, body, "验证码")
	})

	t.Run("languages_use_a_code_not_a_link", func(t *testing.T) {
		enSubject, enBody := svc.buildPasswordResetCodeEmail("654321", "Sub2API", "en")
		zhSubject, zhBody := svc.buildPasswordResetCodeEmail("654321", "Sub2API", "zh-CN")
		hantSubject, hantBody := svc.buildPasswordResetCodeEmail("654321", "Sub2API", "zh-HK")

		assert.Contains(t, enSubject, "Password reset code")
		assert.Contains(t, enBody, "654321")
		assert.Contains(t, zhSubject, "密码重置验证码")
		assert.Contains(t, zhBody, "验证码")
		assert.Contains(t, hantSubject, "密碼重置驗證碼")
		assert.Contains(t, hantBody, "驗證碼")
		assert.NotContains(t, enBody+zhBody+hantBody, "http")
	})
}
