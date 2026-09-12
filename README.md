# yamlscheck

Validates YAML documents against JSON schemas defined in their head comments.

## Usage

```sh
yamlscheck [flags] <yaml-file>...
```

Available flags:

- `-debug`: Enable debug output

Each YAML document should have a head comment defining its schema. Two formats
are supported:

```yaml
# yaml-language-server: $schema=<schema-path-or-url>
```

```yaml
# $schema: <schema-path-or-url>
```

With Docker:

```sh
docker run \
  --rm \
  --volume "$(pwd)/samples:/tmp/samples" \
  docker.io/nikaro/yamlscheck:latest \
  /tmp/samples/test.yml
```
