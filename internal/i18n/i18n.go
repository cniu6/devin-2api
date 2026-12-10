// Package i18n 提供面板等人类可读界面的多语言文案查找。
//
// 文案存放在 locales/*.json（//go:embed 进二进制），key 为英文点分命名。
// 查找顺序：指定 locale → 回退 en → 回退 key 本身（绝不 panic）。
// 新增语言：复制 en.json 为 <locale>.json 翻译后在 Locales 注册即可。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

//go:embed locales/*.json
var localeFS embed.FS

// Locales 是编译进二进制的语言代码列表（小写归一化后比较）。
// en 是 source of truth，永远排在首位作为回退。
var Locales = []string{"en", "zh-cn"}

// DefaultLocale 是回退语言；缺失 key 时最终回退到它。
const DefaultLocale = "en"

var catalogs = map[string]map[string]string{}

func init() {
	for _, locale := range append([]string{DefaultLocale}, Locales...) {
		data, err := localeFS.ReadFile("locales/" + locale + ".json")
		if err != nil {
			// 编译期资源缺失属于开发错误，直接 panic 让测试/构建暴露。
			panic(fmt.Sprintf("i18n: missing locale file %s: %v", locale, err))
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			panic(fmt.Sprintf("i18n: bad locale file %s: %v", locale, err))
		}
		catalogs[locale] = catalog
	}
}

// Normalize 把任意 locale 标签归一化为受支持的语言代码：
// "zh-CN"、"zh_CN"、"zh" → "zh-cn"；"en-US" → "en"；未知 → ""。
// 规则：去掉地区/变体后缀取主语言子标签，再匹配以它开头的受支持 locale
// （最长前缀优先，保证 zh-cn 优先于假想的 zh）。
func Normalize(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return ""
	}
	// 去掉地区/变体后缀：zh-CN → zh，en-GB → en
	base := tag
	if idx := strings.IndexAny(base, "-_"); idx > 0 {
		base = base[:idx]
	}
	// 最长前缀优先；只在子标签边界匹配（locale==base 或 locale 以 base- 开头），
	// 避免 enm（中古英语）误配 en、zha（壮语）误配 zh-cn。
	best := ""
	for _, locale := range Locales {
		if locale == base || strings.HasPrefix(locale, base+"-") {
			if len(locale) > len(best) {
				best = locale
			}
		}
	}
	return best
}

// Resolve 从 HTTP 请求的 Accept-Language 头解析最佳受支持语言。
// 解析每段的 q 值（缺省 1.0）：跳过 q=0 的显式排除项，取 q 最高者，
// 同分时按出现顺序（先出现者优先）。无头、无匹配或全部未知时返回 DefaultLocale。
func Resolve(r *http.Request) string {
	if r == nil {
		return DefaultLocale
	}
	best := ""
	bestQ := -1.0
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		seg := strings.TrimSpace(part)
		if seg == "" {
			continue
		}
		tag := strings.TrimSpace(strings.SplitN(seg, ";", 2)[0])
		q := parseQ(seg)
		if q <= 0 {
			continue // 显式排除（q=0）
		}
		locale := Normalize(tag)
		if locale == "" {
			continue
		}
		// q 更高者胜；同分时先出现者胜（严格大于保证顺序优先）
		if q > bestQ {
			best, bestQ = locale, q
		}
	}
	if best != "" {
		return best
	}
	return DefaultLocale
}

// parseQ 解析 Accept-Language 段中的 ;q= 参数；缺省或非法时返回 1.0。
func parseQ(seg string) float64 {
	idx := strings.Index(seg, ";")
	if idx < 0 {
		return 1.0
	}
	for _, param := range strings.Split(seg[idx+1:], ";") {
		param = strings.TrimSpace(param)
		if !strings.HasPrefix(param, "q=") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64)
		if err != nil {
			return 1.0
		}
		return q
	}
	return 1.0
}

// T 返回 locale 下 key 的文案；支持 fmt.Sprintf 风格参数。
// 缺失时回退 DefaultLocale，再缺失返回 key 本身（便于发现漏翻译）。
func T(locale, key string, args ...any) string {
	if catalog, ok := catalogs[locale]; ok {
		if s, ok := catalog[key]; ok {
			return applyArgs(s, args)
		}
	}
	if locale != DefaultLocale {
		if catalog, ok := catalogs[DefaultLocale]; ok {
			if s, ok := catalog[key]; ok {
				return applyArgs(s, args)
			}
		}
	}
	return key
}

// applyArgs 在没有参数时原样返回；有参数时做 Sprintf（格式错误也原样返回，
// 面板文案错误不该让整个请求失败）。
func applyArgs(s string, args []any) string {
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// MustHaveKey 用于测试：报告 key 在指定 locale 是否存在。
func MustHaveKey(locale, key string) bool {
	catalog, ok := catalogs[locale]
	if !ok {
		return false
	}
	_, exists := catalog[key]
	return exists
}

// Catalog 返回指定 locale 的完整文案表（只读副本的底层 map，调用方不应修改）。
// 未知 locale 回退 DefaultLocale。
func Catalog(locale string) map[string]string {
	if catalog, ok := catalogs[locale]; ok {
		return catalog
	}
	return catalogs[DefaultLocale]
}

// FromEnv 返回基于环境变量的最佳语言（CLI 等无 HTTP 头的场景）：
// 按 POSIX 优先级依次检查 LC_ALL、LC_MESSAGES、LANG；无匹配回退 DefaultLocale。
func FromEnv(getenv func(string) string) string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale := Normalize(getenv(key)); locale != "" {
			return locale
		}
	}
	return DefaultLocale
}
