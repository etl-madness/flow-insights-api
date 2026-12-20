package version

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed product_version.json
var productVersionJSON []byte

type Metadata struct {
	Version     string `json:"version"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

var Current = load()

func load() Metadata {
	var metadata Metadata
	if err := json.Unmarshal(productVersionJSON, &metadata); err != nil {
		panic(fmt.Errorf("parse embedded product_version.json: %w", err))
	}
	return ParseMetadata(metadata)
}

func ParseMetadata(metadata Metadata) Metadata {
	metadata.Version = strings.TrimSpace(metadata.Version)
	metadata.Version = strings.TrimPrefix(strings.TrimPrefix(metadata.Version, "v"), "V")
	metadata.Title = strings.TrimSpace(metadata.Title)
	metadata.Description = strings.TrimSpace(metadata.Description)
	if metadata.Version == "" {
		panic("product_version.json: version is required")
	}
	if metadata.Title == "" {
		panic("product_version.json: title is required")
	}
	if metadata.Description == "" {
		panic("product_version.json: description is required")
	}
	return metadata
}
