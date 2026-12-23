#!/bin/bash
# PostToolUse: formats the Go file that Claude edited. A file that doesn't
# parse stays as it is, and Claude sees why.
file=$(jq -r '.tool_input.file_path // empty')
case "$file" in
"$CLAUDE_PROJECT_DIR"/*.go) ;;
*) exit 0 ;;
esac
[ -f "$file" ] || exit 0
gofmt -w "$file" >&2 || exit 2
