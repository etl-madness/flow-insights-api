package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/etl-madness/flow-insights-api/internal/auth"
	"github.com/etl-madness/flow-insights-api/internal/config"
	restconnector "github.com/etl-madness/flow-insights-api/internal/connector/rest"
	"github.com/etl-madness/flow-insights-api/internal/dashboard"
	"github.com/etl-madness/flow-insights-api/internal/query"
	"github.com/etl-madness/flow-insights-api/internal/source"
	productversion "github.com/etl-madness/flow-insights-api/internal/version"
)

type Server struct {
	cfg                   *config.ServerConfig
	ready                 atomic.Bool
	started               time.Time
	mux                   *http.ServeMux
	sources               *source.Registry
	dashboards            dashboard.StoreInterface
	jwt                   *auth.JWTValidator
	rest                  map[string]*restconnector.Connector
	requestCount          atomic.Uint64
	requestDurationMicros atomic.Uint64
}

func New(cfg *config.ServerConfig) *Server {
	s := &Server{
		cfg:        cfg,
		started:    time.Now().UTC(),
		mux:        http.NewServeMux(),
		sources:    source.NewRegistry(),
		dashboards: dashboard.NewStore(),
		rest:       make(map[string]*restconnector.Connector),
	}
	s.ready.Store(true)
	if cfg.ReportingDSN != "" {
		if sqlStore, err := dashboard.NewSQLStore(cfg.ReportingDSN); err == nil {
			s.dashboards = sqlStore
		} else {
			s.dashboards = dashboard.NewStore()
			s.ready.Store(false)
		}
	} else {
		s.dashboards = dashboard.NewStore()
	}
	mergedKeys := make(map[string]string, len(cfg.JWTSigningKeys)+1)
	for k, v := range cfg.JWTSigningKeys {
		if tk, tv := strings.TrimSpace(k), strings.TrimSpace(v); tk != "" && tv != "" {
			mergedKeys[tk] = tv
		}
	}
	key := strings.TrimSpace(cfg.JWTSigningKey)
	if key == "" && strings.TrimSpace(cfg.JWTSigningKeyFile) != "" {
		data, err := os.ReadFile(cfg.JWTSigningKeyFile)
		if err == nil {
			key = strings.TrimSpace(string(data))
		}
	}
	keyID := strings.TrimSpace(cfg.JWTKeyID)
	if key != "" {
		if keyID == "" {
			keyID = "primary"
		}
		if _, exists := mergedKeys[keyID]; !exists {
			mergedKeys[keyID] = key
		}
	}
	if len(mergedKeys) > 0 {
		if keyID == "" {
			if _, ok := mergedKeys["primary"]; ok {
				keyID = "primary"
			} else {
				for candidate := range mergedKeys {
					keyID = candidate
					break
				}
			}
		}
		s.jwt = auth.NewJWTValidator(mergedKeys, keyID)
	}
	_ = s.sources.Register(source.Config{
		ID:             "telemetry",
		Name:           "Telemetry",
		Type:           "sql",
		Dialect:        "sqlite",
		ReadOnly:       true,
		TimeoutSeconds: 30,
		MaxRows:        10000,
		Enabled:        true,
		DSN:            cfg.DSN,
	})
	if cfg.ReportingDSN != "" {
		_ = s.sources.Register(source.Config{
			ID:             "reporting",
			Name:           "Reporting",
			Type:           "sql",
			Dialect:        dialectFromDSN(cfg.ReportingDSN),
			ReadOnly:       true,
			TimeoutSeconds: 30,
			MaxRows:        10000,
			Enabled:        true,
			DSN:            cfg.ReportingDSN,
		})
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/v1/health", s.health)
	s.mux.HandleFunc("/api/v1/ready", s.readyHandler)
	s.mux.HandleFunc("/api/v1/auth/me", s.authMeHandler)
	s.mux.HandleFunc("/api/v1/query/validate", s.validateQuery)
	s.mux.HandleFunc("/api/v1/query/execute", s.executeQuery)
	s.mux.HandleFunc("/api/v1/dashboards", s.dashboardsHandler)
	s.mux.HandleFunc("/api/v1/dashboards/", s.dashboardHandler)
	s.mux.HandleFunc("/api/v1/sources", s.sourcesHandler)
	s.mux.HandleFunc("/api/v1/sources/", s.sourceHandler)
	s.mux.HandleFunc("/api/v1/source-types", s.sourceTypesHandler)
	s.mux.HandleFunc("/api/v1/monitoring/", s.monitoringHandler)
	s.mux.HandleFunc("/metrics", s.metricsHandler)
}

func (s *Server) Handler() http.Handler {
	return s.authenticationMiddleware(s.mux)
}

func (s *Server) authenticationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			s.requestCount.Add(1)
			s.requestDurationMicros.Add(uint64(time.Since(start).Microseconds()))
		}()
		if r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/ready" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		authMode := strings.ToLower(strings.TrimSpace(s.cfg.AuthMode))
		if authMode == "" {
			next.ServeHTTP(w, r)
			return
		}

		switch authMode {
		case "auto", "hybrid", "both":
			header := strings.TrimSpace(r.Header.Get("Authorization"))
			if len(header) > 7 && strings.EqualFold(header[:7], "Bearer ") {
				principal, status, code, msg := s.authenticateBearer(r, strings.TrimSpace(header[7:]))
				if status != 0 {
					if status == http.StatusUnauthorized {
						w.Header().Add("WWW-Authenticate", `Bearer realm="FlowAPI"`)
					}
					writeJSON(w, status, errorEnvelope(code, msg))
					return
				}
				r = r.WithContext(auth.WithPrincipal(r.Context(), principal))
			} else if username, password, ok := r.BasicAuth(); ok {
				principal, status, code, msg := s.authenticateBasic(r, username, password)
				if status != 0 {
					if status == http.StatusUnauthorized {
						w.Header().Add("WWW-Authenticate", `Basic realm="FlowInsights"`)
					}
					writeJSON(w, status, errorEnvelope(code, msg))
					return
				}
				r = r.WithContext(auth.WithPrincipal(r.Context(), principal))
			} else {
				w.Header().Add("WWW-Authenticate", `Bearer realm="FlowAPI"`)
				w.Header().Add("WWW-Authenticate", `Basic realm="FlowInsights"`)
				writeJSON(w, http.StatusUnauthorized, errorEnvelope("unauthorized", "bearer or basic authentication is required"))
				return
			}
		case "jwt", "bearer":
			header := strings.TrimSpace(r.Header.Get("Authorization"))
			if len(header) <= 7 || !strings.EqualFold(header[:7], "Bearer ") {
				w.Header().Add("WWW-Authenticate", `Bearer realm="FlowAPI"`)
				writeJSON(w, http.StatusUnauthorized, errorEnvelope("unauthorized", "valid bearer authentication is required"))
				return
			}
			principal, status, code, msg := s.authenticateBearer(r, strings.TrimSpace(header[7:]))
			if status != 0 {
				if status == http.StatusUnauthorized {
					w.Header().Add("WWW-Authenticate", `Bearer realm="FlowAPI"`)
				}
				writeJSON(w, status, errorEnvelope(code, msg))
				return
			}
			r = r.WithContext(auth.WithPrincipal(r.Context(), principal))
		case "apibasic", "basic":
			username, password, ok := r.BasicAuth()
			if !ok {
				w.Header().Add("WWW-Authenticate", `Basic realm="FlowInsights"`)
				writeJSON(w, http.StatusUnauthorized, errorEnvelope("unauthorized", "basic authentication is required"))
				return
			}
			principal, status, code, msg := s.authenticateBasic(r, username, password)
			if status != 0 {
				if status == http.StatusUnauthorized {
					w.Header().Add("WWW-Authenticate", `Basic realm="FlowInsights"`)
				}
				writeJSON(w, status, errorEnvelope(code, msg))
				return
			}
			r = r.WithContext(auth.WithPrincipal(r.Context(), principal))
		default:
			writeJSON(w, http.StatusUnauthorized, errorEnvelope("unauthorized", "unsupported authentication mode"))
			return
		}
		requiredPermission := requiredReportingPermission(r.URL.Path, r.Method)
		if requiredPermission != "" {
			principal, ok := auth.PrincipalFromContext(r.Context())
			if !ok || !principal.HasPermission(requiredPermission) {
				writeJSON(w, http.StatusForbidden, errorEnvelope("forbidden", "reporting permission is required"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authenticateBearer(r *http.Request, token string) (auth.Principal, int, string, string) {
	if s.jwt == nil || token == "" {
		return auth.Principal{}, http.StatusUnauthorized, "unauthorized", "valid bearer authentication is required"
	}
	claims, err := s.jwt.Validate(token)
	if err != nil {
		return auth.Principal{}, http.StatusUnauthorized, "unauthorized", "valid bearer authentication is required"
	}
	if claims.JTI != "" {
		revoked, revErr := auth.IsTokenRevoked(r.Context(), s.cfg.DSN, claims.JTI)
		if revErr != nil {
			log.Printf("[flow-insights-api] bearer revocation check failed for %q: %v", claims.Subject, revErr)
			return auth.Principal{}, http.StatusUnauthorized, "authorization_lookup_failed", "unable to verify token revocation status"
		}
		if revoked {
			return auth.Principal{}, http.StatusUnauthorized, "token_revoked", "bearer token has been revoked"
		}
	}
	identities := append([]string{claims.Subject}, claims.Groups...)
	permission, found, err := auth.ResolveFlowAPIPermission(r.Context(), s.cfg.DSN, identities)
	if err != nil {
		log.Printf("[flow-insights-api] bearer permission lookup failed for %q: %v", claims.Subject, err)
		return auth.Principal{}, http.StatusUnauthorized, "authorization_lookup_failed", "unable to resolve reporting authorization"
	}
	if !found {
		return auth.Principal{}, http.StatusForbidden, "forbidden", "no reporting role is assigned"
	}
	return auth.PrincipalForPermission(claims.Subject, claims.AuthSource, claims.Groups, permission), 0, "", ""
}

func (s *Server) authenticateBasic(r *http.Request, username, password string) (auth.Principal, int, string, string) {
	valid, err := auth.AuthenticateBasic(r.Context(), s.cfg.DSN, username, password)
	if err != nil || !valid {
		return auth.Principal{}, http.StatusUnauthorized, "unauthorized", "invalid basic authentication"
	}
	permission, found, err := auth.ResolveFlowAPIPermission(r.Context(), s.cfg.DSN, []string{username})
	if err != nil {
		return auth.Principal{}, http.StatusUnauthorized, "authorization_lookup_failed", "unable to resolve reporting authorization"
	}
	if !found {
		return auth.Principal{}, http.StatusForbidden, "forbidden", "no reporting role is assigned"
	}
	return auth.PrincipalForPermission(username, "local", nil, permission), 0, "", ""
}

func (s *Server) authMeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"authenticated": false,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"authenticated": true,
		"identity":      principal.Identity,
		"auth_source":   principal.AuthSource,
		"groups":        principal.Groups,
		"roles":         principal.Roles,
		"permissions":   principal.Permissions,
	})
}

func requiredReportingPermission(path, method string) string {
	switch {
	case path == "/api/v1/dashboards" && method == http.MethodGet:
		return "insights:dashboard:view"
	case path == "/api/v1/dashboards" && method == http.MethodPost:
		return "insights:dashboard:create"
	case strings.HasPrefix(path, "/api/v1/dashboards/") && method == http.MethodGet:
		return "insights:dashboard:view"
	case strings.HasPrefix(path, "/api/v1/dashboards/") && method == http.MethodPut:
		return "insights:dashboard:update"
	case strings.HasPrefix(path, "/api/v1/dashboards/") && method == http.MethodDelete:
		return "insights:dashboard:delete"
	case strings.Contains(path, "/widgets") && method == http.MethodPost:
		return "insights:dashboard:update"
	case path == "/api/v1/sources" && method == http.MethodGet:
		return "insights:source:view"
	case path == "/api/v1/source-types" && method == http.MethodGet:
		return "insights:source:view"
	case strings.HasSuffix(path, "/test") && method == http.MethodPost:
		return "insights:source:test"
	case strings.HasPrefix(path, "/api/v1/sources") && method == http.MethodPost:
		return "insights:source:admin"
	case strings.HasPrefix(path, "/api/v1/query/execute"):
		return "insights:query:execute"
	case strings.HasPrefix(path, "/api/v1/query/validate"):
		return "insights:query:execute"
	case strings.HasPrefix(path, "/api/v1/monitoring/"):
		return "insights:dashboard:view"
	default:
		return ""
	}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "healthy",
		"service":    "flow-insights-api",
		"version":    productversion.Current.Version,
		"title":      productversion.Current.Title,
		"started_at": s.started,
	})
}

func (s *Server) readyHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	status := http.StatusOK
	state := "ready"
	if !s.ready.Load() {
		status = http.StatusServiceUnavailable
		state = "not_ready"
	}
	writeJSON(w, status, map[string]any{
		"status": state,
	})
}

func (s *Server) SetReady(ready bool) {
	s.ready.Store(ready)
}

func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	count := s.requestCount.Load()
	duration := s.requestDurationMicros.Load()
	_, _ = fmt.Fprintf(w, "# HELP flow_insights_requests_total Total HTTP requests.\n")
	_, _ = fmt.Fprintf(w, "# TYPE flow_insights_requests_total counter\n")
	_, _ = fmt.Fprintf(w, "flow_insights_requests_total %d\n", count)
	_, _ = fmt.Fprintf(w, "# HELP flow_insights_request_duration_microseconds Total HTTP request duration.\n")
	_, _ = fmt.Fprintf(w, "# TYPE flow_insights_request_duration_microseconds counter\n")
	_, _ = fmt.Fprintf(w, "flow_insights_request_duration_microseconds %d\n", duration)
}

func (s *Server) Close() error {
	if s.dashboards == nil {
		return nil
	}
	return s.dashboards.Close()
}

func (s *Server) validateQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var body struct {
		SQL string `json:"sql"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
		return
	}
	if err := query.ValidateReadOnly(body.SQL); err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_sql", err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true})
}

func (s *Server) executeQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var body query.Request
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
		return
	}
	sourceConfig, ok := s.sources.Get(body.SourceID)
	if !ok || !sourceConfig.Enabled {
		writeJSON(w, http.StatusNotFound, errorEnvelope("source_not_found", "source was not found"))
		return
	}
	result, err := query.Execute(r.Context(), body.SourceID, sourceConfig.DSN, body.SQL, body.Parameters, body.Limit, body.TimeoutSeconds)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("query_failed", err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) sourcesHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"sources": s.sources.List()})
	case http.MethodPost:
		var body struct {
			ID           string                    `json:"source_id"`
			Name         string                    `json:"name"`
			BaseURL      string                    `json:"base_url"`
			AllowedHosts []string                  `json:"allowed_hosts"`
			Operations   []restconnector.Operation `json:"operations"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
			return
		}
		if strings.TrimSpace(body.ID) == "" || strings.TrimSpace(body.BaseURL) == "" {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "source_id and base_url are required"))
			return
		}
		connector, err := restconnector.New(body.BaseURL, body.AllowedHosts, body.Operations, 30*time.Second)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_source", err.Error()))
			return
		}
		s.rest[body.ID] = connector
		_ = s.sources.Register(source.Config{ID: body.ID, Name: body.Name, Type: "rest", ReadOnly: true, TimeoutSeconds: 30, MaxRows: 10000, Enabled: true})
		writeJSON(w, http.StatusCreated, map[string]any{"source_id": body.ID, "source_status": "configured"})
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) sourceHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/sources/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "test" {
		writeJSON(w, http.StatusNotFound, errorEnvelope("source_not_found", "source was not found"))
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	sourceID := parts[0]
	connector, ok := s.rest[sourceID]
	if !ok {
		writeJSON(w, http.StatusNotFound, errorEnvelope("source_not_found", "REST source was not found"))
		return
	}
	var body struct {
		Operation  string         `json:"operation"`
		Parameters map[string]any `json:"parameters"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
		return
	}
	result, err := connector.Execute(r.Context(), body.Operation, body.Parameters)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorEnvelope("source_unhealthy", err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source_id":     sourceID,
		"source_status": "healthy",
		"data":          result,
	})
}

func (s *Server) sourceTypesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source_types": []string{"sql", "rest", "autosys", "telemetry"},
	})
}

func (s *Server) monitoringHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/monitoring/"), "/")
	switch {
	case path == "runs":
		writeJSON(w, http.StatusOK, map[string]any{"runs": []any{}, "source_status": "unknown"})
	case strings.HasPrefix(path, "runs/"):
		writeJSON(w, http.StatusOK, map[string]any{"run_id": strings.TrimPrefix(path, "runs/"), "source_status": "unknown"})
	case path == "events":
		writeJSON(w, http.StatusOK, map[string]any{"events": []any{}, "source_status": "unknown"})
	case path == "audit":
		writeJSON(w, http.StatusOK, map[string]any{"events": []any{}, "source_status": "unknown"})
	case path == "sources":
		writeJSON(w, http.StatusOK, map[string]any{"sources": s.sources.List(), "source_status": "unknown"})
	case path == "jobs":
		writeJSON(w, http.StatusOK, map[string]any{"jobs": []any{}, "source_status": "unknown"})
	case strings.HasPrefix(path, "jobs/"):
		parts := strings.Split(path, "/")
		if len(parts) == 2 {
			writeJSON(w, http.StatusOK, map[string]any{"job_name": parts[1], "status": "unknown", "source_status": "unknown"})
		} else if len(parts) == 3 && parts[2] == "runs" {
			writeJSON(w, http.StatusOK, map[string]any{"job_name": parts[1], "runs": []any{}, "source_status": "unknown"})
		} else {
			writeJSON(w, http.StatusNotFound, errorEnvelope("monitoring_resource_not_found", "monitoring resource was not found"))
		}
	default:
		writeJSON(w, http.StatusNotFound, errorEnvelope("monitoring_resource_not_found", "monitoring resource was not found"))
	}
}

func (s *Server) dashboardsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"dashboards": s.dashboards.List("")})
	case http.MethodPost:
		var body dashboard.Dashboard
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
			return
		}
		if strings.TrimSpace(body.Name) == "" {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "name is required"))
			return
		}
		if body.OwnerType == "" {
			body.OwnerType = "user"
		}
		if body.OwnerID == "" {
			body.OwnerID = "anonymous"
		}
		created, err := s.dashboards.Create(body)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errorEnvelope("create_failed", "failed creating dashboard"))
			return
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) dashboardHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/dashboards/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
		return
	}
	dashboardID := parts[0]

	if len(parts) == 4 && parts[1] == "widgets" && parts[3] == "refresh" {
		s.dashboardRefreshHandler(w, r, dashboardID, parts[2])
		return
	}
	if len(parts) == 2 && parts[1] == "widgets" {
		s.dashboardWidgetsHandler(w, r, dashboardID)
		return
	}
	if len(parts) != 1 {
		writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
		return
	}

	switch r.Method {
	case http.MethodGet:
		loaded, ok := s.dashboards.Get(dashboardID)
		if !ok {
			writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
			return
		}
		writeJSON(w, http.StatusOK, loaded)
	case http.MethodPut:
		var body dashboard.Dashboard
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
			return
		}
		if strings.TrimSpace(body.Name) == "" {
			writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "name is required"))
			return
		}
		updated, ok := s.dashboards.Update(dashboardID, body)
		if !ok {
			writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if !s.dashboards.Delete(dashboardID) {
			writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) dashboardWidgetsHandler(w http.ResponseWriter, r *http.Request, dashboardID string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var body dashboard.Widget
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "invalid JSON request"))
		return
	}
	if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.WidgetType) == "" {
		writeJSON(w, http.StatusBadRequest, errorEnvelope("invalid_request", "name and widget_type are required"))
		return
	}
	created, err := s.dashboards.AddWidget(dashboardID, body)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) dashboardRefreshHandler(w http.ResponseWriter, r *http.Request, dashboardID, widgetID string) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	loaded, ok := s.dashboards.Get(dashboardID)
	if !ok {
		writeJSON(w, http.StatusNotFound, errorEnvelope("dashboard_not_found", "dashboard was not found"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dashboard_id": dashboardID,
		"widget_id":    widgetID,
		"refreshed_at": time.Now().UTC(),
		"widget_count": len(loaded.Widgets),
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func methodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Allow", http.MethodGet)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
		"error": map[string]any{
			"code":    "method_not_allowed",
			"message": "method is not allowed",
		},
	})
}

func errorEnvelope(code, message string) map[string]any {
	return map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
}

func dialectFromDSN(dsn string) string {
	_, dialect, _ := query.ParseDSN(dsn)
	return strings.TrimSpace(dialect)
}
