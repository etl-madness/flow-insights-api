package auth

import "testing"

func TestReportingRolePermissions(t *testing.T) {
	permissions := PermissionsForRoles([]string{"insights_viewer", "insights_query_admin"})
	if !containsPermission(permissions, "insights:query:create") {
		t.Fatalf("permissions = %v", permissions)
	}
	if !containsPermission(permissions, "insights:dashboard:view") {
		t.Fatalf("permissions = %v", permissions)
	}
}

func TestPermissionsForFlowAPIPermission(t *testing.T) {
	admin := PermissionsForFlowAPIPermission("all")
	if !containsPermission(admin, "insights:source:admin") {
		t.Fatalf("admin permissions = %v", admin)
	}
	viewer := PermissionsForFlowAPIPermission("read-only")
	if !containsPermission(viewer, "insights:dashboard:view") {
		t.Fatalf("viewer permissions = %v", viewer)
	}
	if PermissionsForFlowAPIPermission("execution-only") != nil {
		t.Fatal("pipeline-only permission should not map to reporting permissions")
	}
}

func containsPermission(permissions []string, target string) bool {
	for _, permission := range permissions {
		if permission == target {
			return true
		}
	}
	return false
}
