package source

import "testing"

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(Config{ID: "telemetry", Name: "Telemetry", Type: "sql", ReadOnly: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	cfg, ok := r.Get("telemetry")
	if !ok || cfg.Name != "Telemetry" {
		t.Fatalf("Get() = %+v, %v", cfg, ok)
	}
	if len(r.List()) != 1 {
		t.Fatalf("List() length = %d", len(r.List()))
	}
}

func TestRegistryRejectsMissingID(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(Config{Name: "missing"}); err == nil {
		t.Fatal("missing source ID should fail")
	}
	if _, ok := r.Get("missing"); ok {
		t.Fatal("missing source should not exist")
	}
}
