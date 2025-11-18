#!/usr/bin/env python3

import argparse
import os
import re
import subprocess
import sys
import tempfile

BIN_REQUIREMENTS = ("check-jsonschema", "yq")


def check_requirements():
    """Check if required commands are available."""
    missing = []

    for app in BIN_REQUIREMENTS:
        if not command_exists(app):
            missing.append(app)

    if missing:
        for app in missing:
            print(f"error: requirement missing -> {app}")
        sys.exit(1)


def command_exists(command):
    """Check if a command exists in PATH."""
    try:
        subprocess.run(
            ["which", command],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=True,
        )
        return True
    except subprocess.CalledProcessError:
        return False


def get_document(index, file):
    """Extract a document by its index."""
    try:
        result = subprocess.run(
            ["yq", "select(document_index == " + str(index) + ")", file],
            capture_output=True,
            text=True,
            check=True,
        )
        return result.stdout
    except subprocess.CalledProcessError as e:
        print(f"Error extracting document {index}: {e}")
        return None


def get_document_indices(file):
    """Get all document indices from a YAML file."""
    try:
        result = subprocess.run(
            ["yq", "document_index", file], capture_output=True, text=True, check=True
        )
        # Parse the output to get indices
        indices = []
        for line in result.stdout.strip().split("\n"):
            if line.strip():
                indices.append(int(line.strip()))
        return indices
    except subprocess.CalledProcessError as e:
        print(f"Error getting document indices: {e}")
        return []


def get_head_comment(file):
    """Get the head comment of a YAML file."""
    try:
        result = subprocess.run(
            ["yq", "head_comment", file], capture_output=True, text=True, check=True
        )
        return result.stdout.strip()
    except subprocess.CalledProcessError as e:
        print(f"Error getting head comment: {e}")
        return ""


def validate_document(schema_file, document_file):
    """Validate a document against its schema."""
    try:
        result = subprocess.run(
            ["check-jsonschema", "--schemafile", schema_file, document_file],
            capture_output=True,
            text=True,
            check=True,
        )
        return True, result.stdout
    except subprocess.CalledProcessError as e:
        return False, e.stderr


def main():
    parser = argparse.ArgumentParser(
        description="Validate YAML documents against schemas in their modelines."
    )
    parser.add_argument("-f", "--file", required=True, help="YAML file to validate")
    parser.add_argument(
        "-d", "--dry-run", action="store_true", help="Show commands without executing"
    )

    args = parser.parse_args()

    # Check requirements
    check_requirements()

    # Check if file exists
    if not os.path.isfile(args.file):
        print(f"error: file not found -> {args.file}")
        sys.exit(1)

    # Schema regex pattern
    schema_regex = re.compile(r"^yaml-language-server\s*:\s*\$schema=(.+)$")

    # Process each document
    indices = get_document_indices(args.file)

    for i in indices:
        # Write document to temporary file
        with tempfile.NamedTemporaryFile(suffix='.yaml', mode='w') as tmpfile:
            # Get document content
            doc_content = get_document(i, args.file)
            if doc_content is None:
                continue

            # Write to temp file
            tmpfile.write(doc_content)
            tmpfile.flush()

            # Get schema from document head comment
            head_comment = get_head_comment(tmpfile.name)
            schema_match = schema_regex.search(head_comment)

            # Skip if schema is not defined
            if not schema_match:
                continue

            schema = schema_match.group(1)

            # Validate document against its schema
            if args.dry_run:
                print(f"check-jsonschema --schemafile {schema} {tmpfile.name}")
                continue

            success, output = validate_document(schema, tmpfile.name)
            if not success:
                print(output, file=sys.stderr)
                sys.exit(1)


if __name__ == "__main__":
    main()
