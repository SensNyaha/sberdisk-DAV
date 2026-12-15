#!/bin/sh
set -eu

# This is installed as the forced command for one dedicated SSH key. It accepts
# no client command or parameters and imports only one provider-verified JWT.
if [ "$#" -ne 0 ] || [ -n "${SSH_ORIGINAL_COMMAND:-}" ]; then
    echo 'SBERDAV_TOKEN_PUSH_REJECTED' >&2
    exit 2
fi

umask 077
exec /usr/sbin/runuser -u sberdav -- \
    /opt/sberdav/current/bin/sberdisk-auth token import \
    --verify --file /run/sberdav-credentials/token.json
