#!/bin/bash
# Lets LajurOps manage users in a Keycloak that was set up before 26.8.
#
# Since 26.8.2 Keycloak only accepts Admin API calls from clients that have the
# "kc-admin-api" client scope; without it, the Users page says that "Keycloak
# refused LajurOps's service account". New installs get it from the realm file. Run this
# once after upgrading Keycloak (running it again changes nothing):
#
#   docker compose exec keycloak bash /opt/lajurops/allow-admin-api.sh
#
# It signs in as the Keycloak administrator from the compose file. If you have
# changed that account in Keycloak, set KC_USER and KC_PASSWORD (exec -e ...).
set -euo pipefail

REALM=${REALM:-lajurops}
CLIENT=${CLIENT:-lajurops-service}
cfg=$(mktemp)
trap 'rm -f "$cfg"' EXIT
kc() { /opt/keycloak/bin/kcadm.sh "$@" --config "$cfg"; }

KC_CLI_PASSWORD=${KC_PASSWORD:-$KC_BOOTSTRAP_ADMIN_PASSWORD} \
  kc config credentials --server http://localhost:8080 --realm master --user "${KC_USER:-$KC_BOOTSTRAP_ADMIN_USERNAME}"

client=$(kc get clients -r "$REALM" -q clientId="$CLIENT" --fields id --format csv --noquotes)
scope=$(kc get client-scopes -r "$REALM" --fields id,name --format csv --noquotes | grep ',kc-admin-api$' | cut -d, -f1 || true)
[ -n "$client" ] || { echo "No client \"$CLIENT\" in realm \"$REALM\"." >&2; exit 1; }
[ -n "$scope" ] || { echo "This Keycloak has no kc-admin-api client scope (it is older than 26.8.2), so there is nothing to do."; exit 0; }
kc update "clients/$client/default-client-scopes/$scope" -r "$REALM"
echo "Done: \"$CLIENT\" may use the Admin API."
