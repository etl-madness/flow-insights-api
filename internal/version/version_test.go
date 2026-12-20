package version

import (
	"strings"
	"testing"
)

func TestProductMetadata(t *testing.T) {
	if strings.TrimSpace(Current.Version) == "" {
		t.Fatal("version is empty")
	}
	if strings.HasPrefix(Current.Version, "v") {
		t.Fatalf("version should not include v prefix: %q", Current.Version)
	}
	if Current.Title == "" {
		t.Fatal("title is empty")
	}
}

func TestParseMetadataNormalization(t *testing.T) {
	parsed := ParseMetadata(Metadata{
		Version:     " v1.2.3 ",
		Title:       " Test API ",
		Description: " Test reporting API ",
	})
	if parsed.Version != "1.2.3" {
		t.Fatalf("version = %q", parsed.Version)
	}
	if parsed.Title != "Test API" {
		t.Fatalf("title = %q", parsed.Title)
	}
}

func TestParseMetadataPanicsForMissingValues(t *testing.T) {
	tests := []Metadata{
		{Title: "Title", Description: "Description"},
		{Version: "1.0.0", Description: "Description"},
		{Version: "1.0.0", Title: "Title"},
	}
	for _, test := range tests {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("missing metadata should panic")
				}
			}()
			_ = ParseMetadata(test)
		}()
	}
}
