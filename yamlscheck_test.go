package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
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

func TestFirstHeadComment(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"map", "# schema\nfoo: bar\n", "# schema"},
		{"seq", "# schema\n- a\n- b\n", "# schema"},
		{"scalar", "# schema\nhello\n", "# schema"},
		{"map with blank line", "# schema\n\nfoo: bar\n", "# schema"},
		{"seq with blank line", "# schema\n\n- a\n", "# schema"},
		{"no comment", "foo: bar\n", ""},
		{"empty", "", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var node yaml.Node
			if err := yaml.Unmarshal([]byte(test.input), &node); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			result := firstHeadComment(&node)
			if result != test.expected {
				t.Errorf("firstHeadComment(%q) = %q; expected %q", test.input, result, test.expected)
			}
		})
	}
}

func TestExtractSchemaFromComment(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"# yaml-language-server: $schema=toto.json", "toto.json"},
		{"#yaml-language-server:$schema=toto.json", ""},
		{"#  yaml-language-server  :  $schema=./schema.json", "./schema.json"},
		{"# yaml-language-server: $schema=http:// example.com", "http:// example.com"},
		{"# $schema: https://example.com/schema.json", "https://example.com/schema.json"},
		{"#$schema:./schema.json", "./schema.json"},
		{"#  $schema:  ./schema.json", "./schema.json"},
		{"no schema here", ""},
		{"yaml-language-server: $schema=toto.json", ""},
	}

	for _, test := range tests {
		result := extractSchemaFromComment(test.input)
		if result != test.expected {
			t.Errorf("extractSchemaFromComment(%q) = %q; expected %q", test.input, result, test.expected)
		}
	}
}

func TestProcessFile(t *testing.T) {
	dir := t.TempDir()

	schema := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(schema, []byte(`{
		"type": "object",
		"properties": {"name": {"type": "string"}},
		"required": ["name"]
	}`), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("missing file", func(t *testing.T) {
		failures := processFile(filepath.Join(dir, "missing.yml"), false)
		if failures != 1 {
			t.Errorf("failures = %d; expected 1", failures)
		}
	})

	t.Run("no schema comment", func(t *testing.T) {
		f := filepath.Join(dir, "no-schema.yml")
		if err := os.WriteFile(f, []byte("foo: bar\n"), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 0 {
			t.Errorf("failures = %d; expected 0", failures)
		}
	})

	t.Run("valid document", func(t *testing.T) {
		f := filepath.Join(dir, "valid.yml")
		content := "# yaml-language-server: $schema=" + schema + "\nname: Alice\n"
		if err := os.WriteFile(f, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 0 {
			t.Errorf("failures = %d; expected 0", failures)
		}
	})

	t.Run("valid document with IDEA comment", func(t *testing.T) {
		f := filepath.Join(dir, "valid-idea.yml")
		content := "# $schema: " + schema + "\nname: Charlie\n"
		if err := os.WriteFile(f, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 0 {
			t.Errorf("failures = %d; expected 0", failures)
		}
	})

	t.Run("valid document with HTTP schema", func(t *testing.T) {
		var gotUserAgent string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotUserAgent = r.Header.Get("User-Agent")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"type": "object", "properties": {"name": {"type": "string"}}, "required": ["name"]}`))
		}))
		defer server.Close()

		f := filepath.Join(dir, "valid-http.yml")
		content := "# yaml-language-server: $schema=" + server.URL + "/schema.json\nname: Dave\n"
		if err := os.WriteFile(f, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 0 {
			t.Errorf("failures = %d; expected 0", failures)
		}
		if gotUserAgent != "yamlscheck" {
			t.Errorf("User-Agent = %q; expected %q", gotUserAgent, "yamlscheck")
		}
	})

	t.Run("invalid document", func(t *testing.T) {
		f := filepath.Join(dir, "invalid.yml")
		content := "# yaml-language-server: $schema=" + schema + "\nage: 30\n"
		if err := os.WriteFile(f, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 1 {
			t.Errorf("failures = %d; expected 1", failures)
		}
	})

	t.Run("multi-document mixed", func(t *testing.T) {
		f := filepath.Join(dir, "multi.yml")
		content := "foo: bar\n---\n# yaml-language-server: $schema=" + schema + "\nname: Bob\n---\n# yaml-language-server: $schema=" + schema + "\nage: 30\n"
		if err := os.WriteFile(f, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 1 {
			t.Errorf("failures = %d; expected 1", failures)
		}
	})

	t.Run("malformed YAML", func(t *testing.T) {
		f := filepath.Join(dir, "bad.yml")
		if err := os.WriteFile(f, []byte("  : invalid\n"), 0644); err != nil {
			t.Fatal(err)
		}
		failures := processFile(f, false)
		if failures != 1 {
			t.Errorf("failures = %d; expected 1", failures)
		}
	})
}
