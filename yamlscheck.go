package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

var schemaRegex = regexp.MustCompile(`^#\s+yaml-language-server\s*:\s*\$schema=(.+)$`)
var schemaRegexIDEA = regexp.MustCompile(`^#\s*\$schema:\s*(.+)$`)

func extractSchemaFromComment(comment string) string {
	for _, re := range []*regexp.Regexp{schemaRegex, schemaRegexIDEA} {
		m := re.FindStringSubmatch(strings.TrimSpace(comment))
		if len(m) >= 2 {
			return m[1]
		}
	}
	return ""
}

// httpURLLoader implements jsonschema.URLLoader for http/https URLs.
type httpURLLoader http.Client

func (l *httpURLLoader) Load(url string) (any, error) {
	client := (*http.Client)(l)
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%s returned status code %d", url, resp.StatusCode)
	}
	defer func() { _ = resp.Body.Close() }()
	return jsonschema.UnmarshalJSON(resp.Body)
}

func newHTTPURLLoader() *httpURLLoader {
	return (*httpURLLoader)(&http.Client{
		Timeout:   15 * time.Second,
		Transport: &userAgentTransport{base: http.DefaultTransport},
	})
}

// userAgentTransport adds a User-Agent header to all outgoing requests.
type userAgentTransport struct {
	base http.RoundTripper
}

func (t *userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", "yamlscheck")
	return t.base.RoundTrip(req)
}

func newCompiler() *jsonschema.Compiler {
	c := jsonschema.NewCompiler()
	c.UseLoader(jsonschema.SchemeURLLoader{
		"file":  jsonschema.FileLoader{},
		"http":  newHTTPURLLoader(),
		"https": newHTTPURLLoader(),
	})
	return c
}

func firstHeadComment(n *yaml.Node) string {
	if n.HeadComment != "" {
		return n.HeadComment
	}
	if len(n.Content) == 0 {
		return ""
	}
	return firstHeadComment(n.Content[0])
}

func isURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme != "" && u.Host != ""
}

func resolveSchemaPath(yamlFile, schema string) string {
	if isURL(schema) || filepath.IsAbs(schema) {
		return schema
	}
	yamlDir := filepath.Dir(yamlFile)
	return filepath.Clean(filepath.Join(yamlDir, schema))
}

func processFile(file string, debug bool) int {
	if debug {
		log.Printf("DEBUG: Processing file %s\n", file)
	}

	f, err := os.Open(file)
	if err != nil {
		log.Printf("ERROR: Cannot open file -> %s: %v\n", file, err)
		return 1
	}
	defer func() { _ = f.Close() }()

	dec := yaml.NewDecoder(f)
	failures := 0
	docIndex := 0

	for {
		var docNode yaml.Node
		err := dec.Decode(&docNode)
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("ERROR: Cannot decode document in %s: %v\n", file, err)
			failures++
			break
		}

		if debug {
			log.Printf("DEBUG: Processing document %d from file %s\n", docIndex, file)
		}

		headComment := firstHeadComment(&docNode)
		schema := extractSchemaFromComment(headComment)
		if schema == "" {
			docIndex++
			continue
		}

		schema = resolveSchemaPath(file, schema)

		if debug {
			log.Printf("DEBUG: Using schema %s for document %d\n", schema, docIndex)
		}

		c := newCompiler()
		sch, err := c.Compile(schema)
		if err != nil {
			log.Printf("ERROR: Cannot compile schema %s: %v\n", schema, err)
			failures++
			docIndex++
			continue
		}

		var v interface{}
		if err := docNode.Decode(&v); err != nil {
			log.Printf("ERROR: Cannot decode document %d: %v\n", docIndex, err)
			failures++
			docIndex++
			continue
		}

		if err := sch.Validate(v); err != nil {
			log.Printf("INFO: %s:doc-%d: %v\n", file, docIndex, err)
			failures++
		} else {
			log.Printf("INFO: %s:doc-%d: ok\n", file, docIndex)
		}

		docIndex++
	}

	return failures
}

func main() {
	var debug bool

	log.SetFlags(0)

	flag.BoolVar(&debug, "debug", false, "Enable debug output")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		log.Printf("ERROR: no files provided\n")
		os.Exit(1)
	}

	failures := 0
	for _, file := range files {
		failures += processFile(file, debug)
	}

	if failures > 0 {
		os.Exit(1)
	}
}
