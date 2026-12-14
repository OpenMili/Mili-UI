#!/bin/sh
# Compatibility for source checkouts. Releases ship a standalone copy of mili.sh.
exec sh "$(dirname -- "$0")/mili.sh" "$@"
