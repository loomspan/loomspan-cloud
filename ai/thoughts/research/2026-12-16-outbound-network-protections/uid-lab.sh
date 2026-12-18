#!/bin/bash
# Requires Linux root ONLY for private namespace setup, rules and identity changes.
set -euo pipefail
test "$EUID" = 0 || { echo "Run in disposable Linux as root with a JDK path." >&2; exit 1; }
lab=$(cd "$(dirname "$0")" && pwd)
test -x "$1/bin/javac"
exec /usr/bin/unshare --net --mount --propagation private --fork /bin/bash -eu -c '
    export PATH=/usr/sbin:/usr/bin:/sbin:/bin
    mount -t tmpfs -o mode=1777 tmpfs /tmp
    mount -n -t tmpfs -o mode=755 tmpfs /run
    exec /usr/bin/python3 -I "$1/uid_lab.py" "$2"
' lab "$lab" "$1"
