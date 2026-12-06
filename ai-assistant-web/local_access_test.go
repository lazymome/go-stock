package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalAccess(t *testing.T) {
	for _, tc := range []struct {
		name, host, origin, site, method, content string
		want                                      int
	}{
		{"local", "127.0.0.1:18888", "", "", "GET", "", 200},
		{"same origin", "localhost:18888", "http://localhost:18888", "same-origin", "POST", "application/json", 200},
		{"rebinding", "attacker.test:18888", "", "", "GET", "", 403},
		{"cross origin", "127.0.0.1:18888", "https://example.com", "", "GET", "", 403},
		{"null origin", "127.0.0.1:18888", "null", "", "POST", "application/json", 403},
		{"image request", "127.0.0.1:18888", "", "cross-site", "GET", "", 403},
		{"simple post", "127.0.0.1:18888", "", "", "POST", "text/plain", 415},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://"+tc.host+"/api/session", nil)
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("Content-Type", tc.content)
			w := httptest.NewRecorder()
			withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
			if w.Header().Get("Access-Control-Allow-Origin") == "*" {
				t.Fatal("wildcard CORS")
			}
		})
	}
}
func TestLocalListenAddress(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:18888", ":18888", "192.168.1.2:18888", "example.com:18888"} {
		t.Setenv("AI_ASSISTANT_WEB_ADDR", addr)
		if _, err := getAddr(); err == nil {
			t.Fatalf("accepted %s", addr)
		}
	}
	t.Setenv("AI_ASSISTANT_WEB_ADDR", "")
	if addr, err := getAddr(); err != nil || addr != "127.0.0.1:18888" {
		t.Fatal(addr, err)
	}
}
