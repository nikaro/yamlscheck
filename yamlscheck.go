package main

import (
	"flag"
	"fmt"
	"log"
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
			log.Printf("ERROR: requirement missing -> %s\n", app)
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

func validateDocument(schemaFile, documentFile string, dryRun, verbose, debug bool) (string, error) {
	cmd := exec.Command("check-jsonschema", "--schemafile", schemaFile, documentFile)

	if verbose || dryRun {
		fmt.Printf("%s\n", cmd.String())
	}

	if debug {
		log.Printf("DEBUG: Running validation command: %s\n", cmd.String())
	}

	if dryRun {
		return "", nil
	}

	output, err := cmd.CombinedOutput()
	out := strings.TrimSpace(string(output))

	if debug {
		log.Printf("DEBUG: Validation output: %s\n", out)
	}

	if err != nil {
		return out, err
	}

	return out, nil
}

func processFile(file string, dryRun, verbose, debug bool) int {
	var failures int

	if debug {
		log.Printf("DEBUG: Processing file %s\n", file)
	}

	// Check if file exists
	if _, err := os.Stat(file); os.IsNotExist(err) {
		log.Printf("ERROR: File not found -> %s\n", file)
		return 1
	}

	// Process each document
	indices, err := getDocumentIndices(file)
	if err != nil {
		log.Printf("ERROR: Cannot get document indices: %v\n", err)
		return 1
	}

	for _, i := range indices {
		// Get document content
		docContent, err := getDocument(i, file)
		if err != nil {
			log.Printf("ERROR: Cannot get document %d: %v\n", i, err)
			continue
		}

		if debug {
			log.Printf("DEBUG: Processing document %d from file %s\n", i, file)
		}

		// Create temporary directory and file
		tempDir, err := os.MkdirTemp("", tempDirPrefix)
		if err != nil {
			log.Printf("ERROR: Cannot create temp directory: %v\n", err)
			continue
		}

		// Clean up temp directory after we're done
		defer func() {
			if err := os.RemoveAll(tempDir); err != nil {
				log.Printf("ERROR: Cannot remove temp directory: %v\n", err)
			}
		}()

		// Write document to temporary file
		tempFile := filepath.Join(tempDir, fmt.Sprintf("doc-%d%s", i, tempFileSuffix))
		if err := os.WriteFile(tempFile, []byte(docContent), 0644); err != nil {
			log.Printf("ERROR: Cannot write temp file: %v\n", err)
			continue
		}

		// Get schema from document head comment
		headComment, err := getHeadComment(tempFile)
		if err != nil {
			log.Printf("ERROR: Cannot get head comment: %v\n", err)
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

		if debug {
			log.Printf("DEBUG: Using schema %s for document %d\n", schema, i)
		}

		// Validate document against its schema
		output, err := validateDocument(schema, tempFile, dryRun, verbose, debug)

		log.Printf("INFO: %s:doc-%d: %s\n", file, i, output)

		if err != nil {
			failures += 1
		}
	}
	return failures
}

func main() {
	var dryRun bool
	var verbose bool
	var debug bool

	// Customize log output to remove date and time
	log.SetFlags(0)

	flag.BoolVar(&dryRun, "dry-run", false, "Do not execute commands")
	flag.BoolVar(&verbose, "verbose", false, "Show commands")
	flag.BoolVar(&debug, "debug", false, "Enable debug output")
	flag.Parse()

	// Check requirements
	if err := checkRequirements(); err != nil {
		os.Exit(1)
	}

	// Get files from command line arguments
	files := flag.Args()

	if len(files) == 0 {
		log.Printf("ERROR: no files provided\n")
		os.Exit(1)
	}

	// Process each file
	failures := 0
	for _, file := range files {
		failures += processFile(file, dryRun, verbose, debug)
	}

	if failures > 0 {
		os.Exit(1)
	}
}
