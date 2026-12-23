//go:build embed

package web

import (
	"bytes"
	"context"
	"encoding/json"
	htmlpkg "html"
	"net/url"
	"strings"
)

// 前端是 SPA，所有页面共用一份 index.html。百度、社交平台预览以及 GPTBot/ClaudeBot
// 等 AI 爬虫基本不执行 JS，只能看到初始 HTML。这里按请求路径在服务端注入
// 每个公开页面独立的 title/description/canonical/og 标签和一段正文摘要，
// 并为后台类页面加 noindex，未知路径返回 404，避免软 404 与重复内容。

// seoTemplateVersion 参与 ETag 计算；修改本文件的页面文案/结构时递增，避免浏览器沿用旧 304。
const seoTemplateVersion = "seo6"

// FrontendURLProvider 可选接口：提供站点对外访问地址（用于生成 canonical 绝对 URL）。
type FrontendURLProvider interface {
	GetFrontendURL(ctx context.Context) string
}

type seoSiteContext struct {
	SiteName    string
	BaseURL     string // 不含末尾斜杠；为空时按请求 Host 推断
	LogoURL     string // 站点 Logo（可能是相对路径）
	FriendLinks []seoFriendLink
}

// seoFriendLink 从注入的公开设置中解析出的友情链接条目。
type seoFriendLink struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Logo        string `json:"logo"`
	Locale      string `json:"locale"`
}

type routeSEO struct {
	Path        string // canonical 路径
	Title       string // 不含站点名
	Description string
	Heading     string
	Body        string
}

// seoKnownTopSegments 是前端路由（frontend/src/router/index.ts）的一级路径。
// 不在列表内的路径返回 404（页面仍是 SPA，前端会渲染 NotFound 视图）。
// 新增一级前端路由时需同步这里。
var seoKnownTopSegments = map[string]struct{}{
	"": {}, "index.html": {},
	"admin": {}, "affiliate": {}, "auth": {}, "available-channels": {}, "batch-image": {},
	"custom": {}, "dashboard": {}, "email-verify": {}, "forgot-password": {}, "home": {},
	"intelligence-test": {}, "invite": {}, "key-usage": {}, "keys": {}, "legal": {}, "login": {},
	"model-plaza": {}, "monitor": {}, "oauth": {}, "orders": {}, "payment": {}, "public": {},
	"pelican-test": {}, "playground": {}, "profile": {}, "purchase": {}, "redeem": {},
	"register": {}, "reset-password": {}, "settings": {}, "setup": {}, "subscriptions": {},
	"tickets": {}, "usage": {},
}

// resolveRouteSEO 返回可被索引的公开页面 SEO 信息；返回 nil 表示该页面不应被索引。
func resolveRouteSEO(path, siteName string) *routeSEO {
	clean := "/" + strings.Trim(path, "/")
	switch {
	case clean == "/" || clean == "/home" || clean == "/index.html":
		return &routeSEO{
			Path:        "/home",
			Title:       "Claude、GPT、Gemini API 接入，面向 AI 编程工具",
			Description: siteName + " 为 Claude Code、Codex CLI 等 AI 编程工具与兼容客户端提供 API 接入：一个 API Key 调用 Claude、OpenAI GPT、Gemini 等模型，支持 Anthropic Messages 与 OpenAI Chat Completions 接口，按量计费，控制台实时查看用量与费用。",
			Heading:     siteName + "：面向 AI 编程工具的 API 接入服务",
			Body:        "注册后创建 API Key，复制模型 ID，按快速开始文档发送请求；调用成功后在控制台查看用量记录、费用和配额。支持 Anthropic Messages 与 OpenAI Chat Completions 两种接口格式。",
		}
	case clean == "/model-plaza":
		return &routeSEO{
			Path:        "/model-plaza",
			Title:       "模型广场：可用模型与价格",
			Description: "按分组浏览 " + siteName + " 当前可用的 Claude、GPT、Gemini 等模型，查看输入、输出与缓存价格。",
			Heading:     "模型广场",
			Body:        "按分组浏览当前可用模型与价格，包括 Anthropic、OpenAI、Gemini 等分组。",
		}
	case clean == "/public/transit":
		return &routeSEO{
			Path:        "/public/transit",
			Title:       "公开模型价格与可用性数据",
			Description: siteName + " 的标准化公开模型价格、充值倍率、分组倍率与可用性监测数据。",
			Heading:     "公开中转资料",
			Body:        "浏览公开模型价格、充值倍率、分组倍率与可用性监测。采集器可通过公开发现接口和快照接口读取结构化资料。",
		}
	case clean == "/pelican-test":
		return &routeSEO{
			Path:        "/pelican-test",
			Title:       "模型智商测试",
			Description: "用固定题目定期检测各分组模型的回答质量，按分组查看最近结果与通过率。",
			Heading:     "模型智商测试",
			Body:        "用固定题目检查模型回答，按分组查看最近结果与通过率。",
		}
	case clean == "/invite":
		return &routeSEO{
			Path:        "/invite",
			Title:       "Referral Program: invite friends and earn rebates",
			Description: "Invite friends to " + siteName + " and earn rebate credit on their top-ups. Transfer rebates to your balance or withdraw USDT via Polygon or BSC.",
			Heading:     siteName + " Referral Program",
			Body:        "Share your invitation link, invite friends to sign up and top up, and earn rebate credit at the current rate. Rebates can be transferred to your balance or withdrawn as USDT on Polygon or BSC.",
		}
	case clean == "/key-usage":
		return &routeSEO{
			Path:        "/key-usage",
			Title:       "API Key 用量查询",
			Description: "输入 API Key 查看实时消费金额与使用状态。",
			Heading:     "API Key 用量查询",
			Body:        "输入您的 API Key 以查看实时消费金额与使用状态。",
		}
	case clean == "/register":
		return &routeSEO{
			Path:        "/register",
			Title:       "注册",
			Description: "注册 " + siteName + " 账号，创建 API Key，按量调用 Claude、GPT、Gemini 等模型。",
			Heading:     "注册 " + siteName,
			Body:        "注册并验证邮箱后，即可在控制台创建 API Key。",
		}
	case clean == "/login":
		return &routeSEO{
			Path:        "/login",
			Title:       "登录",
			Description: "登录 " + siteName + " 控制台，管理 API Key、查看用量与费用。",
			Heading:     "登录 " + siteName,
			Body:        "登录控制台管理 API Key、查看用量与费用。",
		}
	case strings.HasPrefix(clean, "/legal/") && strings.Count(clean, "/") == 2:
		return &routeSEO{
			Path:        clean,
			Title:       "服务协议",
			Description: siteName + " 服务条款、隐私政策等协议文档。",
			Heading:     siteName + " 服务协议",
			Body:        "服务条款、隐私政策等协议文档。",
		}
	}
	return nil
}

// isKnownFrontendPath 判断路径是否属于前端路由，用于区分真实 404。
func isKnownFrontendPath(path string) bool {
	trimmed := strings.Trim(path, "/")
	first, _, _ := strings.Cut(trimmed, "/")
	if first == "public" {
		return strings.Trim(path, "/") == "public/transit"
	}
	_, ok := seoKnownTopSegments[first]
	return ok
}

// parseSEOSiteContext 从注入的公开设置 JSON 中提取 SEO 需要的站点信息。
func parseSEOSiteContext(settingsJSON []byte, baseURL string) seoSiteContext {
	var cfg struct {
		SiteName    string          `json:"site_name"`
		SiteLogo    string          `json:"site_logo"`
		FriendLinks []seoFriendLink `json:"friend_links"`
	}
	_ = json.Unmarshal(settingsJSON, &cfg)
	return seoSiteContext{
		SiteName:    strings.TrimSpace(cfg.SiteName),
		BaseURL:     normalizeSEOBaseURL(baseURL),
		LogoURL:     safeImageURL(cfg.SiteLogo),
		FriendLinks: cfg.FriendLinks,
	}
}

func normalizeSEOBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

// requestBaseURL 在未配置 frontend_url 时按请求推断站点地址（部署在反代/CDN 后默认 https）。
func requestBaseURL(host string, tls bool, forwardedProto string) string {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "/\\ \"'<>") {
		return ""
	}
	scheme := "https"
	proto := strings.ToLower(strings.TrimSpace(forwardedProto))
	if !tls && (proto == "http" || (proto == "" && isLocalHost(host))) {
		scheme = "http"
	}
	return scheme + "://" + host
}

func isLocalHost(host string) bool {
	h := host
	if i := strings.LastIndex(h, ":"); i > 0 && !strings.Contains(h[i:], "]") {
		h = h[:i]
	}
	return h == "localhost" || h == "127.0.0.1" || h == "[::1]"
}

// applyRouteSEO 在已注入设置的 HTML 上叠加路由级 SEO 信息。
func applyRouteSEO(html []byte, path string, site seoSiteContext) []byte {
	siteName := site.SiteName
	if siteName == "" {
		siteName = "Sub2API"
	}
	seo := resolveRouteSEO(path, siteName)
	if seo == nil {
		return replaceOrInsertHeadTag(html, `<meta name="robots"`, `<meta name="robots" content="noindex, nofollow" />`)
	}

	esc := htmlpkg.EscapeString
	fullTitle := seo.Title + " - " + siteName
	if seo.Path == "/home" {
		fullTitle = siteName + " - " + seo.Title
	}
	out := replaceTitle(html, fullTitle)
	out = replaceOrInsertHeadTag(out, `<meta name="description"`, `<meta name="description" content="`+esc(seo.Description)+`" />`)
	out = replaceOrInsertHeadTag(out, `<meta property="og:title"`, `<meta property="og:title" content="`+esc(fullTitle)+`" />`)
	out = replaceOrInsertHeadTag(out, `<meta property="og:description"`, `<meta property="og:description" content="`+esc(seo.Description)+`" />`)
	out = replaceOrInsertHeadTag(out, `<meta property="og:site_name"`, `<meta property="og:site_name" content="`+esc(siteName)+`" />`)

	if site.BaseURL != "" {
		canonical := site.BaseURL + seo.Path
		out = replaceOrInsertHeadTag(out, `<link rel="canonical"`, `<link rel="canonical" href="`+esc(canonical)+`" />`)
		out = replaceOrInsertHeadTag(out, `<meta property="og:url"`, `<meta property="og:url" content="`+esc(canonical)+`" />`)
		if image := absoluteURL(site.BaseURL, site.LogoURL); image != "" && !strings.HasSuffix(strings.ToLower(strings.SplitN(image, "?", 2)[0]), ".svg") {
			out = replaceOrInsertHeadTag(out, `<meta property="og:image"`, `<meta property="og:image" content="`+esc(image)+`" />`)
		}
	}

	return injectAppFallbackContent(out, seo, siteName, site.FriendLinks)
}

func absoluteURL(base, ref string) string {
	if ref == "" || strings.HasPrefix(strings.ToLower(ref), "data:") {
		return ""
	}
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}
	if strings.HasPrefix(ref, "/") && !strings.HasPrefix(ref, "//") {
		return base + ref
	}
	return ""
}

// injectAppFallbackContent 在 #app 容器内放一段语义化正文与站内链接，
// Vue 挂载时会整体替换，不影响正常渲染；不执行 JS 的爬虫可读取到页面内容。
// 首页同时输出后台配置的友情链接，使外链直接出现在服务端 HTML 中便于收录。
func injectAppFallbackContent(html []byte, seo *routeSEO, siteName string, friendLinks []seoFriendLink) []byte {
	marker := []byte(`<div id="app"></div>`)
	if !bytes.Contains(html, marker) {
		return html
	}
	esc := htmlpkg.EscapeString
	var b strings.Builder
	b.WriteString(`<div id="app"><main class="seo-fallback" style="max-width:720px;margin:48px auto;padding:0 16px;font-family:system-ui,sans-serif;color:#334155">`)
	b.WriteString(`<h1>` + esc(seo.Heading) + `</h1>`)
	b.WriteString(`<p>` + esc(seo.Description) + `</p>`)
	if seo.Body != "" && seo.Body != seo.Description {
		b.WriteString(`<p>` + esc(seo.Body) + `</p>`)
	}
	b.WriteString(`<nav><ul>`)
	b.WriteString(`<li><a href="/home">` + esc(siteName) + ` 首页</a></li>`)
	b.WriteString(`<li><a href="/model-plaza">模型广场与价格</a></li>`)
	b.WriteString(`<li><a href="/go/codex">Codex CLI API 接入</a></li>`)
	b.WriteString(`<li><a href="/docs/quickstart.html">快速开始文档</a></li>`)
	b.WriteString(`<li><a href="/register">注册账号</a></li>`)
	b.WriteString(`</ul></nav>`)
	if seo.Path == "/home" {
		b.WriteString(renderSEOFriendLinks(friendLinks, esc))
	}
	b.WriteString(`</main></div>`)
	out := bytes.Replace(html, marker, []byte(b.String()), 1)
	// 支持 JS 的浏览器在首帧前隐藏兜底正文，避免 Vue 挂载前闪现纯文本；
	// 爬虫与禁用 JS 的访客仍能看到内容。脚本带 CSP nonce 占位符，由出口统一替换。
	out = replaceOrInsertHeadTag(out, `<style id="seo-fallback-style"`, `<style id="seo-fallback-style">.js-on .seo-fallback{display:none}</style>`)
	out = replaceOrInsertHeadTag(out, `<script id="seo-fallback-js"`, `<script id="seo-fallback-js" nonce="`+NonceHTMLPlaceholder+`">document.documentElement.classList.add('js-on')</script>`)
	return out
}

// renderSEOFriendLinks 输出友情链接区块；仅渲染 http(s) 绝对地址并转义文本。
// 服务端兜底正文为中文页面，因此只输出所有语言或 zh 的友链。
func renderSEOFriendLinks(friendLinks []seoFriendLink, esc func(string) string) string {
	var items strings.Builder
	for _, link := range friendLinks {
		name := strings.TrimSpace(link.Name)
		href := safeExternalLinkURL(link.URL)
		if name == "" || href == "" {
			continue
		}
		locale := strings.ToLower(strings.TrimSpace(link.Locale))
		if locale != "" && locale != "all" && locale != "zh" {
			continue
		}
		description := strings.TrimSpace(link.Description)
		items.WriteString(`<li>`)
		if logo := safeExternalLogoURL(link.Logo); logo != "" {
			items.WriteString(`<img src="` + esc(logo) + `" alt="" width="24" height="24" loading="lazy" style="vertical-align:middle;margin-right:6px" />`)
		}
		items.WriteString(`<a href="` + esc(href) + `" target="_blank" rel="noopener noreferrer">` + esc(name) + `</a>`)
		if description != "" {
			items.WriteString(` - ` + esc(description))
		}
		items.WriteString(`</li>`)
	}
	if items.Len() == 0 {
		return ""
	}
	return `<section><h2>友情链接</h2><ul>` + items.String() + `</ul></section>`
}

// safeExternalLogoURL 只接受 http(s) 绝对地址或站内根相对路径，用于服务端 HTML 中的友链 Logo。
func safeExternalLogoURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		if strings.ContainsAny(trimmed, "\\\"'<>") {
			return ""
		}
		return trimmed
	}
	return safeExternalLinkURL(trimmed)
}

// safeExternalLinkURL 只接受 http(s) 绝对地址，用于服务端 HTML 中的外链输出。
func safeExternalLinkURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return trimmed
}

func replaceTitle(html []byte, title string) []byte {
	start := bytes.Index(html, []byte("<title>"))
	end := bytes.Index(html, []byte("</title>"))
	if start == -1 || end == -1 || end <= start {
		return html
	}
	var buf bytes.Buffer
	buf.Write(html[:start])
	buf.WriteString("<title>" + htmlpkg.EscapeString(title) + "</title>")
	buf.Write(html[end+len("</title>"):])
	return buf.Bytes()
}

// replaceOrInsertHeadTag 替换以 prefix 开头的首个标签；不存在时插入到 </head> 之前。
func replaceOrInsertHeadTag(html []byte, prefix, tag string) []byte {
	headEnd := bytes.Index(html, []byte("</head>"))
	if headEnd == -1 {
		return html
	}
	start := bytes.Index(html[:headEnd], []byte(prefix))
	var buf bytes.Buffer
	if start == -1 {
		buf.Write(html[:headEnd])
		buf.WriteString(tag + "\n  ")
		buf.Write(html[headEnd:])
		return buf.Bytes()
	}
	endOffset := bytes.IndexByte(html[start:], '>')
	if endOffset == -1 {
		return html
	}
	buf.Write(html[:start])
	buf.WriteString(tag)
	buf.Write(html[start+endOffset+1:])
	return buf.Bytes()
}
