package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRenderPageLocaleNegotiation 验证：
//   - 配置固定语言时忽略 Accept-Language；
//   - auto 时按 Accept-Language 协商；
//   - 无头/未知语言回退 en。
func TestRenderPageLocaleNegotiation(t *testing.T) {
	cases := []struct {
		name       string
		language   string
		acceptLang string
		wantLang   string
		wantText   string
	}{
		{"auto+negative zh", "auto", "zh-CN,zh;q=0.9,en;q=0.8", "zh-cn", "控制台"},
		{"auto+english", "auto", "en-US,en;q=0.9", "en", "Console"},
		{"auto+unknown falls back", "auto", "fr-FR,fr;q=0.9", "en", "Console"},
		{"auto+no header", "auto", "", "en", "Console"},
		{"fixed zh overrides header", "zh-cn", "en-US", "zh-cn", "控制台"},
		{"fixed en overrides header", "en", "zh-CN", "en", "Console"},
		{"empty means auto", "", "zh-CN", "zh-cn", "控制台"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handler{language: tc.language}
			request := httptest.NewRequest(http.MethodGet, "/panel", nil)
			if tc.acceptLang != "" {
				request.Header.Set("Accept-Language", tc.acceptLang)
			}
			page := string(h.renderPage(loginTemplates, loginPage, request))
			if !strings.Contains(page, `<html lang="`+tc.wantLang+`"`) {
				t.Errorf("lang attr = want %q, got page starting: %.120q", tc.wantLang, page)
			}
			if !strings.Contains(page, tc.wantText) {
				t.Errorf("page missing expected text %q", tc.wantText)
			}
			// I18N 注入必须是合法 JSON 且含当前语言文案
			if !strings.Contains(page, `"panel.title"`) {
				t.Errorf("page missing injected I18N catalog")
			}
		})
	}
}

// TestRenderDashboardPage 验证主面板页渲染（含模型表头文案）。
func TestRenderDashboardPage(t *testing.T) {
	h := &Handler{language: "en"}
	request := httptest.NewRequest(http.MethodGet, "/panel", nil)
	page := string(h.renderPage(dashboardTemplates, dashboardPage, request))
	for _, want := range []string{`<html lang="en"`, "Devin·2API Console", "Recent requests", "No matching models"} {
		if !strings.Contains(page, want) {
			t.Errorf("dashboard page (en) missing %q", want)
		}
	}
	// 不应残留未渲染的 tr 标记
	if strings.Contains(page, `{{tr `) {
		t.Errorf("dashboard page contains unrendered tr markers")
	}
	if strings.Contains(page, `{{.Lang}}`) || strings.Contains(page, `{{.I18N}}`) {
		t.Errorf("dashboard page contains unrendered data markers")
	}
}

// TestRenderDashboardPageZh 验证中文渲染。
func TestRenderDashboardPageZh(t *testing.T) {
	h := &Handler{language: "zh-cn"}
	request := httptest.NewRequest(http.MethodGet, "/panel", nil)
	page := string(h.renderPage(dashboardTemplates, dashboardPage, request))
	for _, want := range []string{`<html lang="zh-cn"`, "Devin·2API 控制台", "最近请求", "无匹配模型"} {
		if !strings.Contains(page, want) {
			t.Errorf("dashboard page (zh-cn) missing %q", want)
		}
	}
	if strings.Contains(page, `{{tr `) {
		t.Errorf("dashboard page contains unrendered tr markers")
	}
}

// TestLoginErrorMessagesLocalized 验证登录 API 错误消息随 locale 变化。
func TestLoginErrorMessagesLocalized(t *testing.T) {
	cases := []struct {
		language   string
		acceptLang string
		want       string
	}{
		{"auto", "zh-CN", "密码错误"},
		{"auto", "en-US", "Wrong password"},
		{"zh-cn", "en-US", "密码错误"},
		{"en", "zh-CN", "Wrong password"},
	}
	for _, tc := range cases {
		h := &Handler{password: "secret", language: tc.language, sessionTokens: map[string]time.Time{}}
		request := httptest.NewRequest(http.MethodPost, "/panel/login", strings.NewReader("password=wrong"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Accept-Language", tc.acceptLang)
		recorder := httptest.NewRecorder()
		h.handleLogin(recorder, request)
		body := recorder.Body.String()
		if !strings.Contains(body, tc.want) {
			t.Errorf("language=%q accept=%q: body = %q, want containing %q", tc.language, tc.acceptLang, body, tc.want)
		}
	}
}
