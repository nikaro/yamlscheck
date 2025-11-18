# yamlscheck

Validates YAML documents against schemas defined in their head comments.

## Requirements

- `check-jsonschema`
- `yq`

## Usage

```bash
go run yamlscheck.go -file <yaml-file>
```

Each YAML document should have a head comment defining its schema:

```yaml
# yaml-language-server: $schema=<schema-path-or-url>
```
