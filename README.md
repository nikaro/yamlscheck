# yamlscheck

Validates YAML documents against schemas defined in their head comments.

## Requirements

- `check-jsonschema`
- `yq`

## Usage

```sh
go run yamlscheck.go -file <yaml-file>
```

Each YAML document should have a head comment defining its schema:

```yaml
# yaml-language-server: $schema=<schema-path-or-url>
```

With Docker:

```sh
docker run \
  --rm \
  --volume "$(pwd)/samples:/tmp/samples" \
  docker.io/nikaro/yamlscheck:latest \
  -file /tmp/samples/test.yml
```
