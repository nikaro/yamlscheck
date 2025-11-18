package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

const tempDirPrefix = "yamlscheck-"
const tempFileSuffix = ".yaml"

var binRequirements = []string{"check-jsonschema", "yq"}
var schemaRegex = regexp.MustCompile(`^yaml-language-server\s*:\s*\$schema=(.+)$`)

func checkRequirements() error {
	var missing []string

	for _, app := range binRequirements {
		if _, err := exec.LookPath(app); err != nil {
			missing = append(missing, app)
		}
	}

	if len(missing) > 0 {
		for _, app := range missing {
			fmt.Fprintf(os.Stderr, "error: requirement missing -> %s\n", app)
		}
		return fmt.Errorf("missing requirements")
	}

	return nil
}

func getDocument(index int, file string) (string, error) {
	cmd := exec.Command("yq", "select(document_index == "+strconv.Itoa(index)+")", file)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("error extracting document %d: %v", index, err)
	}
	return string(output), nil
}

func getDocumentIndices(file string) ([]int, error) {
	cmd := exec.Command("yq", "document_index", file)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("error getting document indices: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var indices []int

	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			index, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil {
				return nil, fmt.Errorf("error parsing document index: %v", err)
			}
			indices = append(indices, index)
		}
	}

	return indices, nil
}

func isURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != "" && u.Host != ""
}

func resolveSchemaPath(yamlFile, schema string) string {
	// If schema path is a URL, use it as-is
	// Otherwise, if it's a relative path, resolve it relative to the YAML file's directory
	if !isURL(schema) && !filepath.IsAbs(schema) {
		yamlDir := filepath.Dir(yamlFile)
		schema = filepath.Join(yamlDir, schema)
		schema = filepath.Clean(schema)
	}
	return schema
}

func getHeadComment(file string) (string, error) {
	cmd := exec.Command("yq", "head_comment", file)
	output, err := cmd.Output()
	if err != nil {
		// Handle case where yq returns non-zero exit code for empty comments
		if exitErr, ok := err.(*exec.ExitError); ok {
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.ExitStatus() != 0 {
				// Return empty string for documents without head comments
				return "", nil
			}
		}
		return "", fmt.Errorf("error getting head comment: %v", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func validateDocument(schemaFile, documentFile string, dryRun, verbose bool) (string, error) {
	cmd := exec.Command("check-jsonschema", "--schemafile", schemaFile, documentFile)

	if verbose || dryRun {
		fmt.Printf("%s\n", cmd.String())
	}

	if dryRun {
		return "", nil
	}

	output, err := cmd.CombinedOutput()

	if err != nil {
		return string(output), err
	}

	return string(output), nil
}

func main() {
	var (
		file     string
		dryRun   bool
		verbose  bool
		failures int
	)

	flag.StringVar(&file, "file", "", "YAML file to validate")
	flag.BoolVar(&dryRun, "dry-run", false, "Do not execute commands")
	flag.BoolVar(&verbose, "verbose", false, "Show commands")
	flag.Parse()

	// Check requirements
	if err := checkRequirements(); err != nil {
		os.Exit(1)
	}

	// Check if file exists
	if _, err := os.Stat(file); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "error: file not found -> %s\n", file)
		os.Exit(1)
	}

	// Process each document
	indices, err := getDocumentIndices(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting document indices: %v\n", err)
		os.Exit(1)
	}

	for _, i := range indices {
		// Get document content
		docContent, err := getDocument(i, file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting document %d: %v\n", i, err)
			continue
		}

		// Create temporary directory and file
		tempDir, err := os.MkdirTemp("", tempDirPrefix)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating temp directory: %v\n", err)
			continue
		}

		// Clean up temp directory after we're done
		defer func() {
			if err := os.RemoveAll(tempDir); err != nil {
				fmt.Fprintf(os.Stderr, "Error removing temp directory: %v\n", err)
			}
		}()

		// Write document to temporary file
		tempFile := filepath.Join(tempDir, fmt.Sprintf("doc-%d%s", i, tempFileSuffix))
		if err := os.WriteFile(tempFile, []byte(docContent), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing temp file: %v\n", err)
			continue
		}

		// Get schema from document head comment
		headComment, err := getHeadComment(tempFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting head comment: %v\n", err)
			continue
		}

		schemaMatch := schemaRegex.FindStringSubmatch(headComment)

		// Skip if schema is not defined
		if len(schemaMatch) < 2 {
			continue
		}

		schema := schemaMatch[1]

		// Resolve schema path relative to the YAML file if needed
		schema = resolveSchemaPath(file, schema)

		// Validate document against its schema
		output, err := validateDocument(schema, tempFile, dryRun, verbose)

		fmt.Fprintf(os.Stderr, "%s:doc-%d: %s", file, i, output)

		if err != nil {
			failures += 1
		}
	}
	if failures > 0 {
		os.Exit(1)
	}
}
