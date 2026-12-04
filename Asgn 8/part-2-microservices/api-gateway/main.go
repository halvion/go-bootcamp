package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func proxyTo(rawURL string) *httputil.ReverseProxy {
	target, err := url.Parse(rawURL)
	if err != nil {
		log.Fatalf("invalid service url %q: %v", rawURL, err)
	}
	return httputil.NewSingleHostReverseProxy(target)
}

func main() {
	core := proxyTo(getEnv("CORE_URL", "http://localhost:8081"))
	payment := proxyTo(getEnv("PAYMENT_URL", "http://localhost:8082"))

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case path == "/api/v1/transactions/pay" || strings.HasPrefix(path, "/api/v1/transactions/pay/"):
			payment.ServeHTTP(w, r)
		case strings.HasPrefix(path, "/api/v1/"):
			core.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})

	port := getEnv("PORT", "8080")
	log.Printf("api-gateway listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}
