package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEnvAndAssets(t *testing.T) {
	store := NewStore(t.TempDir())
	srv := httptest.NewServer(NewServerMux(store))
	defer srv.Close()

	for _, path := range []string{"/api/health", "/api/env", "/api/progress", "/", "/curriculum.json", "/app.js", "/styles.css", "/logo.svg", "/logo.png", "/manifest.webmanifest", "/sw.js", "/robots.txt"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, res.StatusCode)
		}
	}
}

func TestLiveRunAndProgress(t *testing.T) {
	store := NewStore(t.TempDir())
	srv := httptest.NewServer(NewServerMux(store))
	defer srv.Close()

	tests := []struct {
		lang string
		code string
	}{
		{"go", "package main\nimport \"fmt\"\nfunc main(){ fmt.Println(\"nf-go-ok\") }"},
		{"python", "print('nf-py-ok')"},
		{"javascript", "console.log('nf-js-ok')"},
		{"sql", "CREATE TABLE x(v INT); INSERT INTO x VALUES(7); SELECT v FROM x;"},
	}
	for _, tc := range tests {
		b, _ := json.Marshal(map[string]string{"language": tc.lang, "code": tc.code})
		res, err := http.Post(srv.URL+"/api/run", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatalf("POST /api/run (%s) failed: %v", tc.lang, err)
		}
		var out struct {
			Ok     bool   `json:"ok"`
			Stdout string `json:"stdout"`
			Stderr string `json:"stderr"`
		}
		_ = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if !out.Ok {
			t.Fatalf("Run %s failed: stdout=%s stderr=%s", tc.lang, out.Stdout, out.Stderr)
		}
	}
}
