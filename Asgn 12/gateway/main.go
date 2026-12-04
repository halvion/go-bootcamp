package main

import (
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"instagram/shared"
)

type route struct {
	prefix string
	proxy  *httputil.ReverseProxy
}

func newProxy(log *zap.Logger, env, fallback string) *httputil.ReverseProxy {
	target, err := url.Parse(shared.Env(env, fallback))
	if err != nil {
		log.Fatal("bad service url", zap.String("env", env), zap.Error(err))
	}
	return httputil.NewSingleHostReverseProxy(target)
}

func main() {
	log := shared.NewLogger()
	defer log.Sync()

	users := newProxy(log, "USER_SERVICE_URL", "http://localhost:8081")
	posts := newProxy(log, "POST_SERVICE_URL", "http://localhost:8082")
	notifs := newProxy(log, "NOTIFICATION_SERVICE_URL", "http://localhost:8083")
	routes := []route{
		{"/api/v1/users", users},
		{"/api/v1/posts", posts},
		{"/api/v1/feed", posts},
		{"/api/v1/tags", posts},
		{"/images/", posts},
		{"/api/v1/notifications", notifs},
	}

	r := shared.NewRouter("gateway", log)
	r.NoRoute(func(c *gin.Context) {
		for _, rt := range routes {
			if strings.HasPrefix(c.Request.URL.Path, rt.prefix) {
				c.Set("route", rt.prefix)
				rt.proxy.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		c.Set("route", "not found")
		shared.Fail(c, 404, "not found")
	})

	port := shared.Env("PORT", "8080")
	log.Info("gateway listening", zap.String("port", port))
	if err := r.Run(":" + port); err != nil {
		log.Fatal("server stopped", zap.Error(err))
	}
}
