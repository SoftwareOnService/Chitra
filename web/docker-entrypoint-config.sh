#!/bin/sh
set -eu

escape_js() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

cat <<EOF > /usr/share/nginx/html/config.js
window.__CHITRA_ENV__ = {
  VITE_OIDC_ISSUER: "$(escape_js "${VITE_OIDC_ISSUER:-}")",
  VITE_OIDC_CLIENT_ID: "$(escape_js "${VITE_OIDC_CLIENT_ID:-}")",
  VITE_OIDC_AUDIENCE: "$(escape_js "${VITE_OIDC_AUDIENCE:-}")",
  VITE_OIDC_SCOPE: "$(escape_js "${VITE_OIDC_SCOPE:-}")",
  VITE_OIDC_GOOGLE_IDP_ID: "$(escape_js "${VITE_OIDC_GOOGLE_IDP_ID:-}")",
  VITE_API_BASE_URL: "$(escape_js "${VITE_API_BASE_URL:-}")",
  VITE_ROOT_FOLDER_ID: "$(escape_js "${VITE_ROOT_FOLDER_ID:-}")"
};
EOF

