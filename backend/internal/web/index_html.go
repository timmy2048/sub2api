//go:build embed

package web

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/locale"
	"github.com/gin-gonic/gin"
)

func writeIndexHTML(c *gin.Context, content []byte, etag string) {
	lang := requestHTMLLang(c)
	content = locale.InjectHTMLLang(content, lang)
	if etag != "" {
		c.Header("ETag", etagForLang(etag, lang))
	}
	c.Header("Vary", "Cookie, Accept-Language")
	applyHTMLNoCacheHeaders(c.Writer.Header())
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}
