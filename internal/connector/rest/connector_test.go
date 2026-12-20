package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestConnectorGETAndPOST(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jobs" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jobs":[{"name":"NIGHTLY"}]}`))
			return
		}
		if r.URL.Path == "/jobs" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"accepted":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	connector, err := New(server.URL, []string{"127.0.0.1"}, []Operation{
		{Name: "list_jobs", Method: http.MethodGet, Path: "/jobs"},
		{Name: "refresh_jobs", Method: http.MethodPost, Path: "/jobs"},
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connector.Execute(context.Background(), "list_jobs", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := connector.Execute(context.Background(), "refresh_jobs", map[string]any{"force": true}); err != nil {
		t.Fatal(err)
	}
}

func TestHostAllowList(t *testing.T) {
	_, err := New("https://example.com", []string{"blocked.example"}, []Operation{
		{Name: "get", Method: http.MethodGet, Path: "/"},
	}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	connector, err := New("https://example.com", []string{"allowed.example"}, nil, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connector.Execute(context.Background(), "get", nil); err == nil {
		t.Fatal("operation should not exist")
	}
}

func TestConnectorValidationAndFailures(t *testing.T) {
	if _, err := New("ftp://example.com", nil, nil, time.Second); err == nil {
		t.Fatal("invalid scheme should fail")
	}
	if _, err := New("https://example.com", nil, []Operation{{Name: "", Method: "GET", Path: "/"}}, time.Second); err == nil {
		t.Fatal("missing operation name should fail")
	}
	if _, err := New("https://example.com", nil, []Operation{{Name: "delete", Method: "DELETE", Path: "/"}}, time.Second); err == nil {
		t.Fatal("unsupported method should fail")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	connector, err := New(server.URL, []string{"127.0.0.1"}, []Operation{{Name: "bad", Method: "GET", Path: "/bad"}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connector.Execute(context.Background(), "bad", nil); err == nil {
		t.Fatal("HTTP 500 should fail")
	}

	connector, err = New(server.URL, []string{"blocked.example"}, []Operation{{Name: "host", Method: "GET", Path: "/"}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connector.Execute(context.Background(), "host", nil); err == nil {
		t.Fatal("blocked host should fail")
	}
}
