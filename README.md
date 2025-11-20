# yamlscheck

Validates YAML documents against schemas defined in their head comments.

## Requirements

- `check-jsonschema`
- `yq`

## Usage

```sh
yamlscheck [flags] <yaml-file>...
```

Available flags:

- `-dry-run`: Do not execute commands
- `-verbose`: Show commands being executed
- `-debug`: Enable debug output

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
  /tmp/samples/test.yml
```
