package i18n

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestCatalogsParse 保证两个 locale 文件都能解析且非空。
func TestCatalogsParse(t *testing.T) {
	for _, locale := range Locales {
		if !MustHaveKey(locale, "panel.title") {
			t.Errorf("locale %q missing panel.title", locale)
		}
	}
}

// TestKeyParity 保证 en 与 zh-cn 的 key 集合完全一致——
// 新增/删除文案时两个文件必须同步改，否则 CI 失败。
func TestKeyParity(t *testing.T) {
	enKeys := keySet(t, "en")
	zhKeys := keySet(t, "zh-cn")
	for k := range enKeys {
		if !zhKeys[k] {
			t.Errorf("key %q exists in en but missing in zh-cn", k)
		}
	}
	for k := range zhKeys {
		if !enKeys[k] {
			t.Errorf("key %q exists in zh-cn but missing in en", k)
		}
	}
}

func keySet(t *testing.T, locale string) map[string]bool {
	t.Helper()
	data, err := localeFS.ReadFile("locales/" + locale + ".json")
	if err != nil {
		t.Fatalf("read locale %s: %v", locale, err)
	}
	var catalog map[string]string
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatalf("parse locale %s: %v", locale, err)
	}
	keys := make(map[string]bool, len(catalog))
	for k := range catalog {
		keys[k] = true
	}
	return keys
}

// TestFallback 验证缺失 key 的回退链：未知 locale → en → key 本身。
func TestFallback(t *testing.T) {
	if got := T("en", "panel.title"); got != "Devin·2API Console" {
		t.Errorf("en lookup = %q", got)
	}
	if got := T("zh-cn", "panel.title"); got != "Devin·2API 控制台" {
		t.Errorf("zh-cn lookup = %q", got)
	}
	// 未知 locale 回退 en
	if got := T("fr", "panel.title"); got != "Devin·2API Console" {
		t.Errorf("unknown locale fallback = %q", got)
	}
	// 未知 key 返回 key 本身
	if got := T("en", "does.not.exist"); got != "does.not.exist" {
		t.Errorf("missing key = %q", got)
	}
	// 参数插值
	if got := T("en", "handler.tooManyAttempts", 5); got != "Too many attempts, try again in 5 minute(s)" {
		t.Errorf("args = %q", got)
	}
}

// TestNormalize 验证 locale 标签归一化。
func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"zh-CN": "zh-cn",
		"zh_CN": "zh-cn",
		"zh":    "zh-cn",
		"ZH-tw": "zh-cn", // zh 前缀匹配到 zh-cn
		"en":    "en",
		"en-US": "en",
		"en-GB": "en",
		"fr":    "",
		"":      "",
		"  en ": "en",
		"de-AT": "",
		// 子标签边界：不能把以 en/zh 开头的其他语言误配
		"enm": "", // 中古英语
		"zha": "", // 壮语
		"zhx": "", // 不存在的 zh 变体
		"enk": "", // 不应匹配
	}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

// TestResolveQValues 验证 Accept-Language 的 q 值处理：
// q=0 排除、按 q 排序、同分按顺序。
func TestResolveQValues(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"zh-CN;q=0, en;q=1", "en"},          // zh 被显式排除
		{"zh-CN;q=0.1, en;q=0.9", "en"},      // en 权重更高
		{"zh-CN;q=0.9, en;q=0.1", "zh-cn"},   // zh 权重更高
		{"en;q=0.8, zh-CN;q=0.9", "zh-cn"},   // 顺序无关，只看 q
		{"zh-CN, en", "zh-cn"},               // 无 q 默认 1.0，先出现者优先
		{"en, zh-CN", "en"},                  // 同上
		{"zh-CN;q=0", "en"},                  // 唯一项被排除 → 回退默认
		{"fr;q=0.5, en;q=0.5", "en"},         // 未知语言跳过
		{"", "en"},                           // 无头 → 默认
		{"zh-CN;q=abc, en", "zh-cn"},         // 非法 q 视为 1.0
		{"en-US,en;q=0.9,zh-CN;q=0.8", "en"}, // 真实浏览器常见头
	}
	for _, tc := range cases {
		request := httptest.NewRequest(http.MethodGet, "/panel", nil)
		if tc.header != "" {
			request.Header.Set("Accept-Language", tc.header)
		}
		if got := Resolve(request); got != tc.want {
			t.Errorf("Resolve(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}
