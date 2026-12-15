#!/bin/sh
set -eu

# This is installed as the forced command for one dedicated SSH key. It accepts
# no client command or parameters and imports only one provider-verified JWT.
if [ "$#" -ne 0 ] || [ -n "${SSH_ORIGINAL_COMMAND:-}" ]; then
    echo 'SBERDAV_TOKEN_PUSH_REJECTED' >&2
    exit 2
fi

umask 077
# The attended bootstrap/import may leave the current token root-owned. The
# fixed importer runs as sberdav and must be able to read it before it can
# preserve or atomically replace it after provider verification.
/usr/local/libexec/sberdav-auth-token-owner /run/sberdav-credentials/token.json
exec /usr/sbin/runuser -u sberdav -- \
    /opt/sberdav/current/bin/sberdisk-auth token import \
    --verify --file /run/sberdav-credentials/token.json
