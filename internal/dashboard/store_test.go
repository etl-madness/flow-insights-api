package dashboard

import (
	"database/sql"
	"os"
	"testing"
)

func TestDashboardCRUD(t *testing.T) {
	store := NewStore()
	created, err := store.Create(Dashboard{Name: "Operations", OwnerType: "user", OwnerID: "test-user"})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.OwnerID != "test-user" {
		t.Fatalf("created = %+v", created)
	}

	updated, ok := store.Update(created.ID, Dashboard{Name: "Updated", OwnerType: "user", OwnerID: "test-user"})
	if !ok || updated.Name != "Updated" {
		t.Fatalf("updated = %+v, %v", updated, ok)
	}
	if _, ok := store.Get(created.ID); !ok {
		t.Fatal("dashboard missing")
	}
	if !store.Delete(created.ID) {
		t.Fatal("delete failed")
	}
	if _, ok := store.Get(created.ID); ok {
		t.Fatal("deleted dashboard returned")
	}
}

func TestDashboardWidget(t *testing.T) {
	store := NewStore()
	dashboard, err := store.Create(Dashboard{Name: "Operations", OwnerType: "team", OwnerID: "operations"})
	if err != nil {
		t.Fatal(err)
	}
	widget, err := store.AddWidget(dashboard.ID, Widget{Name: "Runs", WidgetType: "table", SourceID: "telemetry"})
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok := store.Get(dashboard.ID)
	if !ok || len(loaded.Widgets) != 1 {
		t.Fatalf("loaded = %+v, %v", loaded, ok)
	}
	if loaded.Widgets[0].ID != widget.ID {
		t.Fatalf("widget ID = %q", loaded.Widgets[0].ID)
	}
}

func TestSQLStoreSQLite(t *testing.T) {
	store, err := NewSQLStore("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	created, err := store.Create(Dashboard{Name: "SQL Operations", OwnerType: "team", OwnerID: "operations"})
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok := store.Get(created.ID)
	if !ok || loaded.Name != "SQL Operations" {
		t.Fatalf("loaded = %+v, %v", loaded, ok)
	}
	widget, err := store.AddWidget(created.ID, Widget{Name: "Runs", WidgetType: "table", SourceID: "telemetry"})
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok = store.Get(created.ID)
	if !ok || len(loaded.Widgets) != 1 || loaded.Widgets[0].ID != widget.ID {
		t.Fatalf("loaded widgets = %+v, %v", loaded.Widgets, ok)
	}
}

func TestSQLiteMigrationFile(t *testing.T) {
	content, err := os.ReadFile("../../migrations/sqlite/001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(content)); err != nil {
		t.Fatalf("SQLite migration failed: %v", err)
	}
	var count int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM sqlite_master
		WHERE type='table' AND name LIKE 'insights_%'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 7 {
		t.Fatalf("migration table count = %d, want 7", count)
	}
}

func TestMemoryStoreListUpdateDeleteAndClose(t *testing.T) {
	store := NewStore()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	first, err := store.Create(Dashboard{Name: "One", OwnerType: "user", OwnerID: "alice", Layout: map[string]any{"cols": 2}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(Dashboard{Name: "Two", OwnerType: "team", OwnerID: "ops"})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.List("")) != 2 {
		t.Fatalf("list all = %d", len(store.List("")))
	}
	if len(store.List("alice")) != 1 {
		t.Fatalf("list alice = %d", len(store.List("alice")))
	}
	updated, ok := store.Update(first.ID, Dashboard{Name: "One Updated", Description: "updated", OwnerType: "team", OwnerID: "ops", Layout: map[string]any{"cols": 3}})
	if !ok || updated.Name != "One Updated" {
		t.Fatalf("update = %+v, %v", updated, ok)
	}
	_ = copyMap(nil)
	if !store.Delete(second.ID) {
		t.Fatal("delete failed")
	}
	if store.Delete(second.ID) {
		t.Fatal("second delete should fail")
	}
	if _, ok := store.Get(second.ID); ok {
		t.Fatal("deleted dashboard should be missing")
	}
	if _, ok := store.Update("missing", Dashboard{Name: "missing"}); ok {
		t.Fatal("update missing should fail")
	}
}

func TestSQLStoreListUpdateDelete(t *testing.T) {
	store, err := NewSQLStore("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	created, err := store.Create(Dashboard{Name: "Persistent", OwnerType: "user", OwnerID: "alice", Layout: map[string]any{"cols": 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(store.List("")) != 1 || len(store.List("alice")) != 1 {
		t.Fatalf("SQL list mismatch")
	}
	updated, ok := store.Update(created.ID, Dashboard{Name: "Updated", Description: "changed", Layout: map[string]any{"cols": 4}})
	if !ok || updated.Name != "Updated" || updated.OwnerID != "alice" {
		t.Fatalf("SQL update = %+v, %v", updated, ok)
	}
	if !store.Delete(created.ID) {
		t.Fatal("SQL delete failed")
	}
	if store.Delete(created.ID) {
		t.Fatal("second SQL delete should fail")
	}
	if _, ok := store.Get(created.ID); ok {
		t.Fatal("deleted SQL dashboard should be missing")
	}
	if _, ok := store.Update("missing", Dashboard{Name: "missing"}); ok {
		t.Fatal("missing SQL update should fail")
	}
}
