package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/config"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

func signTestHS256JWT(t *testing.T, kid, secret string, payload map[string]any) string {
	t.Helper()
	header := map[string]any{"alg": "HS256", "typ": "JWT"}
	if kid != "" {
		header["kid"] = kid
	}
	hBytes, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	pBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hBytes) + "." + base64.RawURLEncoding.EncodeToString(pBytes)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestHybridAuthAndRevocation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "auth.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	hash, err := bcrypt.GenerateFromPassword([]byte("s3cr3t"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE flow_api_users (username TEXT PRIMARY KEY, password_hash TEXT, permission TEXT, is_active INTEGER);
		CREATE TABLE flow_api_token_state (jti TEXT PRIMARY KEY, token_kind TEXT, expires_at DATETIME, created_at DATETIME);
	`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO flow_api_users (username, password_hash, permission, is_active) VALUES ('alice', ?, 'all', 1)`, string(hash))
	if err != nil {
		t.Fatal(err)
	}

	srv := New(&config.ServerConfig{
		DSN:      "sqlite://" + dbPath,
		AuthMode: "Auto",
		JWTKeyID: "k2",
		JWTSigningKeys: map[string]string{
			"k1": "old-secret-key-value",
			"k2": "new-secret-key-value",
		},
	})

	// 1. Bearer JWT with kid=k2 and aud=["flow-api","flow-insights-api"] succeeds
	now := time.Now().UTC().Unix()
	token := signTestHS256JWT(t, "k2", "new-secret-key-value", map[string]any{
		"iss":      "FlowAPI",
		"aud":      []string{"flow-api", "flow-insights-api"},
		"sub":      "alice",
		"jti":      "jti-valid-1",
		"iat":      now,
		"nbf":      now - 10,
		"exp":      now + 3600,
		"auth_src": "local",
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "bearer "+token)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for hybrid Bearer JWT, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Basic Auth also succeeds in Auto/Hybrid mode
	reqBasic := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	reqBasic.SetBasicAuth("alice", "s3cr3t")
	recBasic := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBasic, reqBasic)
	if recBasic.Code != http.StatusOK {
		t.Fatalf("expected 200 for hybrid Basic auth, got %d: %s", recBasic.Code, recBasic.Body.String())
	}

	// 3. Revoked jti in flow_api_token_state is rejected with 401
	_, err = db.Exec(`INSERT INTO flow_api_token_state (jti, token_kind, expires_at, created_at) VALUES (?, 'jwt_revoke', ?, ?)`,
		"jti-valid-1", time.Now().UTC().Add(time.Hour), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	reqRevoked := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	reqRevoked.Header.Set("Authorization", "Bearer "+token)
	recRevoked := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recRevoked, reqRevoked)
	if recRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked JWT, got %d: %s", recRevoked.Code, recRevoked.Body.String())
	}

	// 4. Wrong audience is rejected
	badAudToken := signTestHS256JWT(t, "k2", "new-secret-key-value", map[string]any{
		"iss": "FlowAPI",
		"aud": []string{"other-service"},
		"sub": "alice",
		"exp": now + 3600,
	})
	reqBadAud := httptest.NewRequest(http.MethodGet, "/api/v1/dashboards", nil)
	reqBadAud.Header.Set("Authorization", "Bearer "+badAudToken)
	recBadAud := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBadAud, reqBadAud)
	if recBadAud.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong audience, got %d", recBadAud.Code)
	}
}
