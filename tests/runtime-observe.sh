#!/bin/sh
# Run only as an entry point for the disposable disconnected exercise.
set -eu
umask 077
role=$1
shift
test -d /observations
grep -q ' /observations tmpfs ' /proc/mounts
# -s 0 omits all payload buffers. Suppress strace output outside tmpfs.
trace() {
    follow=-f
    if [ "$role" = browser ]; then follow=-ff; fi
    exec /counter/loader --library-path /counter /counter/strace \
       "$follow" -qq -s 0 -e trace=socket,connect,sendto,sendmsg,sendmmsg \
       -o /observations/calls "$@"
}
case "$role" in
database) trace "$@" ;;
browser)
    code=0
    (trace "$@") || code=$?
    gate=0
    awk -v role=browser -v resolverFile=/etc/resolv.conf -f /counter/runtime-observe.awk /observations/calls.* >&2 || gate=$?
    # Reserve status 1 for an observed peer. Never treat a test failure
    # as a successful browser step with a failed network check.
    if [ "$code" -ne 0 ]; then exit 2; fi
    exit "$gate"
    ;;
*) exit 2 ;;
esac
