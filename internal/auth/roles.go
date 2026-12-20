package auth

import "strings"

var ReportingRoles = map[string][]string{
	"insights_viewer":       {"insights:dashboard:view", "insights:source:view"},
	"insights_builder":      {"insights:dashboard:view", "insights:dashboard:create", "insights:dashboard:update", "insights:source:view", "insights:query:execute", "insights:export"},
	"insights_query_admin":  {"insights:dashboard:view", "insights:dashboard:create", "insights:dashboard:update", "insights:source:view", "insights:query:execute", "insights:query:create", "insights:export"},
	"insights_source_admin": {"insights:dashboard:view", "insights:source:view", "insights:source:test", "insights:source:admin"},
	"insights_admin":        {"insights:dashboard:view", "insights:dashboard:create", "insights:dashboard:update", "insights:dashboard:delete", "insights:source:view", "insights:source:test", "insights:source:admin", "insights:query:execute", "insights:query:create", "insights:export"},
}

func PermissionsForRoles(roles []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, role := range roles {
		for _, permission := range ReportingRoles[strings.ToLower(strings.TrimSpace(role))] {
			if !seen[permission] {
				seen[permission] = true
				result = append(result, permission)
			}
		}
	}
	return result
}

func PermissionsForFlowAPIPermission(permission string) []string {
	switch strings.ToLower(strings.TrimSpace(permission)) {
	case "all", "admin", "*":
		return PermissionsForRoles([]string{"insights_admin"})
	case "read-only", "read_only", "read", "readonly", "viewer":
		return PermissionsForRoles([]string{"insights_viewer"})
	default:
		return nil
	}
}
