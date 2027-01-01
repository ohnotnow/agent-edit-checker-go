#!/bin/sh
# Prints the CHANGELOG.md section for a version, without its heading, for
# use as the release notes. Fails when there is no section or it is empty,
# so a release cannot go out without notes.
#
# usage: scripts/release-notes.sh <version>      (v0.6.0 or 0.6.0)

set -eu

if [ $# -ne 1 ]; then
    echo "usage: $0 <version>" >&2
    exit 64
fi
version=${1#v}
changelog="$(dirname "$0")/../CHANGELOG.md"

# The section runs to the next version heading, or to the link list that
# ends the file. $(...) drops the trailing blank lines.
notes=$(awk -v heading="## [$version]" '
    index($0, heading) == 1 { found = 1; next }
    found && (/^## \[/ || /^\[[^]]*\]: /) { exit }
    found && (started || NF) { started = 1; print }
' "$changelog")

if [ -z "$notes" ]; then
    echo "CHANGELOG.md has no notes for $version" >&2
    exit 1
fi
printf '%s\n' "$notes"
