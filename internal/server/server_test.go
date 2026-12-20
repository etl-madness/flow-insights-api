package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/config"
)

func TestHealth(t *testing.T) {
	s := New(&config.ServerConfig{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("health JSON error = %v", err)
	}
	if body["status"] != "healthy" {
		t.Fatalf("health body = %v", body)
	}
	if body["version"] == nil || body["title"] == nil {
		t.Fatalf("health version metadata missing: %v", body)
	}
}

func TestReady(t *testing.T) {
	s := New(&config.ServerConfig{})
	s.SetReady(false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready status = %d", rec.Code)
	}
}

func TestValidateQuery(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/query/validate", strings.NewReader(`{"sql":"SELECT 1 AS n"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("validate status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestExecuteSQLiteQuery(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/query/execute", strings.NewReader(`{"source_id":"telemetry","sql":"SELECT 42 AS run_count","limit":100,"timeout_seconds":5}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("execute status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["source_id"] != "telemetry" {
		t.Fatalf("execute body = %v", body)
	}
}

func TestDashboardCRUDAndWidget(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboards", strings.NewReader(`{"name":"Operations","owner_type":"team","owner_id":"operations"}`))
	createRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id := created["dashboard_id"].(string)

	widgetReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboards/"+id+"/widgets", strings.NewReader(`{"name":"Runs","widget_type":"table","source_id":"telemetry"}`))
	widgetRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(widgetRec, widgetReq)
	if widgetRec.Code != http.StatusCreated {
		t.Fatalf("widget status = %d, body = %s", widgetRec.Code, widgetRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards/"+id, nil)
	getRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d", getRec.Code)
	}
}

func TestReportingDatabasePersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "reporting.db")
	cfg := &config.ServerConfig{DSN: "sqlite://:memory:", ReportingDSN: "sqlite://" + dbPath}
	s := New(cfg)
	defer s.Close()

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboards", strings.NewReader(`{"name":"Persistent","owner_type":"team","owner_id":"operations"}`))
	createRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	s2 := New(cfg)
	defer s2.Close()
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards/"+created["dashboard_id"].(string), nil)
	getRec := httptest.NewRecorder()
	s2.Handler().ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("persisted get status = %d, body = %s", getRec.Code, getRec.Body.String())
	}
}

func TestRESTSourceTest(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jobs":[]}`))
	}))
	defer upstream.Close()

	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	createBody := `{"source_id":"mock-rest","name":"Mock REST","base_url":"` + upstream.URL + `","allowed_hosts":["127.0.0.1"],"operations":[{"name":"jobs","method":"GET","path":"/jobs"}]}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/sources", strings.NewReader(createBody))
	createRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("register source status = %d, body = %s", createRec.Code, createRec.Body.String())
	}

	testReq := httptest.NewRequest(http.MethodPost, "/api/v1/sources/mock-rest/test", strings.NewReader(`{"operation":"jobs","parameters":{}}`))
	testRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(testRec, testReq)
	if testRec.Code != http.StatusOK {
		t.Fatalf("test source status = %d, body = %s", testRec.Code, testRec.Body.String())
	}
}

func TestMonitoringEndpoints(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	for _, path := range []string{
		"/api/v1/monitoring/runs",
		"/api/v1/monitoring/events",
		"/api/v1/monitoring/audit",
		"/api/v1/monitoring/sources",
		"/api/v1/monitoring/jobs",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
	}
}

func TestMetricsEndpoint(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "flow_insights_requests_total") {
		t.Fatalf("metrics body = %s", rec.Body.String())
	}
}

func TestServerErrorAndMethodPaths(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	tests := []struct {
		method string
		path   string
		body   string
		status int
	}{
		{http.MethodPost, "/api/v1/health", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/ready", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/query/execute", `{`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/query/execute", `{"source_id":"missing","sql":"SELECT 1"}`, http.StatusNotFound},
		{http.MethodPost, "/api/v1/query/execute", `{"source_id":"telemetry","sql":"DELETE FROM run"}`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/query/validate", `{`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/query/validate", `{"sql":"DELETE FROM run"}`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/sources", `{`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/sources", `{"source_id":"","base_url":"https://example.com"}`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/sources/missing/test", `{}`, http.StatusNotFound},
		{http.MethodGet, "/api/v1/source-types", "", http.StatusOK},
		{http.MethodGet, "/api/v1/monitoring/runs/run-1", "", http.StatusOK},
		{http.MethodGet, "/api/v1/monitoring/jobs/job-1", "", http.StatusOK},
		{http.MethodGet, "/api/v1/monitoring/jobs/job-1/runs", "", http.StatusOK},
		{http.MethodGet, "/api/v1/monitoring/unknown", "", http.StatusNotFound},
		{http.MethodPost, "/api/v1/dashboards", `{`, http.StatusBadRequest},
		{http.MethodPost, "/api/v1/dashboards", `{"name":""}`, http.StatusBadRequest},
		{http.MethodGet, "/api/v1/dashboards/missing", "", http.StatusNotFound},
		{http.MethodPut, "/api/v1/dashboards/missing", `{"name":"Missing"}`, http.StatusNotFound},
		{http.MethodDelete, "/api/v1/dashboards/missing", "", http.StatusNotFound},
		{http.MethodPost, "/api/v1/dashboards/missing/widgets", `{"name":"Runs","widget_type":"table"}`, http.StatusNotFound},
		{http.MethodPost, "/api/v1/dashboards/missing/widgets/widget-1/refresh", `{}`, http.StatusNotFound},
		{http.MethodPost, "/api/v1/dashboards/missing/unknown", `{}`, http.StatusNotFound},
		{http.MethodPost, "/api/v1/dashboards", `{"name":"Operations","owner_type":"team","owner_id":"ops"}`, http.StatusCreated},
	}
	for _, test := range tests {
		req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != test.status {
			t.Errorf("%s %s status = %d, want %d, body=%s", test.method, test.path, rec.Code, test.status, rec.Body.String())
		}
	}
}

func TestDashboardUpdateWidgetsAndRefresh(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:"})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboards", strings.NewReader(`{"name":"Ops","owner_type":"team","owner_id":"ops"}`))
	createRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(createRec, createReq)
	var created map[string]any
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	id := created["dashboard_id"].(string)

	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/dashboards/"+id, strings.NewReader(`{"name":"Updated","owner_type":"team","owner_id":"ops"}`))
	updateRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d", updateRec.Code)
	}

	widgetReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboards/"+id+"/widgets", strings.NewReader(`{"name":"Runs","widget_type":"table","source_id":"telemetry"}`))
	widgetRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(widgetRec, widgetReq)
	var widget map[string]any
	_ = json.Unmarshal(widgetRec.Body.Bytes(), &widget)
	widgetID := widget["widget_id"].(string)

	refreshReq := httptest.NewRequest(http.MethodPost, "/api/v1/dashboards/"+id+"/widgets/"+widgetID+"/refresh", nil)
	refreshRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(refreshRec, refreshReq)
	if refreshRec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d", refreshRec.Code)
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/v1/dashboards/"+id, nil)
	deleteRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", deleteRec.Code)
	}
}

func TestAuthenticationModes(t *testing.T) {
	s := New(&config.ServerConfig{DSN: "sqlite://:memory:", AuthMode: "JWT"})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("JWT missing status = %d", rec.Code)
	}

	s = New(&config.ServerConfig{DSN: "sqlite://:memory:", AuthMode: "unsupported"})
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unsupported auth status = %d", rec.Code)
	}

	s = New(&config.ServerConfig{DSN: "sqlite://:memory:", AuthMode: "ApiBasic"})
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Basic missing status = %d", rec.Code)
	}
}

func TestJWTAuthenticationSuccess(t *testing.T) {
	key := "shared-test-secret"
	header, _ := json.Marshal(map[string]any{"alg": "HS256", "typ": "JWT", "kid": "primary"})
	payload, _ := json.Marshal(map[string]any{"sub": "test-user", "exp": time.Now().Add(time.Hour).Unix()})
	headerEncoded := base64.RawURLEncoding.EncodeToString(header)
	payloadEncoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(headerEncoded + "." + payloadEncoded))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	token := headerEncoded + "." + payloadEncoded + "." + signature

	s := New(&config.ServerConfig{
		DSN:           "sqlite://:memory:",
		AuthMode:      "JWT",
		JWTSigningKey: key,
		JWTKeyID:      "primary",
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("JWT valid status = %d, body=%s", rec.Code, rec.Body.String())
	}
}
