//go:build embed

package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const seoTestHTML = `<!doctype html><html lang="zh-CN"><head>
<title>Old</title>
<meta name="description" content="old" />
<meta property="og:title" content="old" />
<meta property="og:image" content="/logo.svg" />
</head><body><div id="app"></div></body></html>`

func TestApplyRouteSEO_PublicPage(t *testing.T) {
	site := seoSiteContext{SiteName: "Demo", BaseURL: "https://example.com", LogoURL: "https://cdn.example.com/logo.png"}
	out := string(applyRouteSEO([]byte(seoTestHTML), "/model-plaza", site))

	assert.Contains(t, out, "<title>模型广场：可用模型与价格 - Demo</title>")
	assert.Contains(t, out, `<link rel="canonical" href="https://example.com/model-plaza" />`)
	assert.Contains(t, out, `<meta property="og:url" content="https://example.com/model-plaza" />`)
	assert.Contains(t, out, `<meta property="og:image" content="https://cdn.example.com/logo.png" />`)
	assert.Contains(t, out, "<h1>模型广场</h1>")
	assert.NotContains(t, out, `content="old"`)
	assert.NotContains(t, out, `noindex`)
}

func TestApplyRouteSEO_RootCanonicalizesToHome(t *testing.T) {
	out := string(applyRouteSEO([]byte(seoTestHTML), "/", seoSiteContext{SiteName: "Demo", BaseURL: "https://example.com"}))
	assert.Contains(t, out, `<link rel="canonical" href="https://example.com/home" />`)
}

func TestApplyRouteSEO_PrivatePageIsNoindex(t *testing.T) {
	out := string(applyRouteSEO([]byte(seoTestHTML), "/admin/users", seoSiteContext{SiteName: "Demo", BaseURL: "https://example.com"}))
	assert.Contains(t, out, `<meta name="robots" content="noindex, nofollow" />`)
	assert.NotContains(t, out, `rel="canonical"`)
	assert.Contains(t, out, `<div id="app"></div>`)
}

func TestApplyRouteSEO_EscapesSiteName(t *testing.T) {
	out := string(applyRouteSEO([]byte(seoTestHTML), "/home", seoSiteContext{SiteName: `<script>x</script>`, BaseURL: "https://example.com"}))
	assert.NotContains(t, out, "<script>x</script>")
}

func TestIsKnownFrontendPath(t *testing.T) {
	for _, p := range []string{"/", "/home", "/admin/users", "/legal/terms", "/tickets/1", "/index.html"} {
		assert.True(t, isKnownFrontendPath(p), p)
	}
	for _, p := range []string{"/this-page-does-not-exist", "/wp-login.php", "/users/123"} {
		assert.False(t, isKnownFrontendPath(p), p)
	}
}

func TestRequestBaseURL(t *testing.T) {
	assert.Equal(t, "https://example.com", requestBaseURL("example.com", false, ""))
	assert.Equal(t, "http://localhost:8080", requestBaseURL("localhost:8080", false, ""))
	assert.Equal(t, "http://example.com", requestBaseURL("example.com", false, "http"))
	assert.Equal(t, "", requestBaseURL(`evil.com"><script>`, false, ""))
}

func TestFrontendServer_UnknownPathReturns404WithSPA(t *testing.T) {
	server, err := NewFrontendServer(&mockSettingsProvider{settings: map[string]string{"site_name": "Demo"}})
	require.NoError(t, err)

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.CSPNonceKey, "n")
		c.Next()
	})
	router.Use(server.Middleware())

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/this-page-does-not-exist", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Header().Get("Content-Type"), "text/html")
	assert.Equal(t, "noindex, nofollow", w.Header().Get("X-Robots-Tag"))

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/home", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, w.Header().Get("X-Robots-Tag"))
}

func TestApplyRouteSEO_HomeRendersFriendLinksInHTML(t *testing.T) {
	site := seoSiteContext{
		SiteName: "Demo",
		BaseURL:  "https://example.com",
		FriendLinks: []seoFriendLink{
			{Name: "Example <Site>", URL: "https://partner.example.com/path?a=1&b=2", Description: "Partner", Logo: "https://partner.example.com/logo.png"},
			{Name: "Chinese", URL: "https://zh.example.com", Logo: "/logo.png", Locale: "zh"},
			{Name: "English", URL: "https://en.example.com", Locale: "en"},
			{Name: "Evil", URL: "javascript:alert(1)"},
		},
	}

	out := string(applyRouteSEO([]byte(seoTestHTML), "/home", site))
	assert.Contains(t, out, "<h2>友情链接</h2>")
	assert.Contains(t, out, `<a href="https://partner.example.com/path?a=1&amp;b=2" target="_blank" rel="noopener noreferrer">Example &lt;Site&gt;</a>`)
	assert.Contains(t, out, `<a href="https://zh.example.com" target="_blank" rel="noopener noreferrer">Chinese</a>`)
	assert.Contains(t, out, "Partner")
	assert.Contains(t, out, `<img src="https://partner.example.com/logo.png"`)
	assert.Contains(t, out, `<img src="/logo.png"`)
	assert.NotContains(t, out, "https://en.example.com")
	assert.NotContains(t, out, "javascript:alert(1)")

	other := string(applyRouteSEO([]byte(seoTestHTML), "/model-plaza", site))
	assert.NotContains(t, other, "<h2>友情链接</h2>")
}
