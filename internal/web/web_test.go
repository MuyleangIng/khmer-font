package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetTriesAgain(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls++; calls < 3 {
			http.Error(w, "busy", http.StatusBadGateway)
			return
		}
		io.WriteString(w, "ok")
	}))
	defer server.Close()
	req, _ := http.NewRequest("GET", server.URL, nil)
	res, err := Get(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); string(body) != "ok" || calls != 3 {
		t.Errorf("%q after %d calls", body, calls)
	}
}
