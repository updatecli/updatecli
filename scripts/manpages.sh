#!/bin/sh
set -e
rm -rf manpages
mkdir manpages
page=$(go run . man)
printf '%s\n' "$page" | gzip -n -9 >manpages/updatecli.1.gz
