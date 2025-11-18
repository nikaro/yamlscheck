package main

import (
	"path/filepath"
	"testing"
)

func TestIsURL(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"http://example.com/schema.json", true},
		{"https://example.com/schema.json", true},
		{"ftp://example.com/schema.json", true},
		{"schema.json", false},
		{"/path/to/schema.json", false},
		{"../schema.json", false},
		{"./schema.json", false},
		{"", false},
		{"http://", false},
		{"https://", false},
		{"not-a-url", false},
	}

	for _, test := range tests {
		result := isURL(test.input)
		if result != test.expected {
			t.Errorf("isURL(%q) = %v; expected %v", test.input, result, test.expected)
		}
	}
}

func TestResolveSchemaPath(t *testing.T) {
	tests := []struct {
		yamlFile string
		schema   string
		expected string
	}{
		{"/path/to/file.yaml", "http://example.com/schema.json", "http://example.com/schema.json"},
		{"/path/to/file.yaml", "https://example.com/schema.json", "https://example.com/schema.json"},
		{"/path/to/file.yaml", "/absolute/schema.json", "/absolute/schema.json"},
		{"/path/to/file.yaml", "relative/schema.json", "/path/to/relative/schema.json"},
		{"/path/to/file.yaml", "../parent/schema.json", "/path/parent/schema.json"},
		{"/path/to/file.yaml", "./current/schema.json", "/path/to/current/schema.json"},
		{"file.yaml", "relative/schema.json", "relative/schema.json"},
		{"/file.yaml", "../parent/schema.json", "/parent/schema.json"},
	}

	for _, test := range tests {
		result := resolveSchemaPath(test.yamlFile, test.schema)
		// Use filepath.Clean to normalize paths for comparison
		expected := filepath.Clean(test.expected)
		result = filepath.Clean(result)

		if result != expected {
			t.Errorf("resolveSchemaPath(%q, %q) = %q; expected %q", test.yamlFile, test.schema, result, expected)
		}
	}
}
