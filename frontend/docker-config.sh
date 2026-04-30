#!/bin/sh
set -eu

api_base=${API_BASE:-/api}
ws_base=${WS_BASE:-auto}
backend_url=${BACKEND_URL:-http://backend:8000}

escape_js() {
  printf '%s' "$1" | sed "s/\\\\/\\\\\\\\/g; s/'/\\\\'/g"
}

cat > /usr/share/nginx/html/config.js <<EOF
(function () {
  var wsBase = '$(escape_js "$ws_base")';
  if (wsBase === 'auto') {
    wsBase = (window.location.protocol === 'https:' ? 'wss://' : 'ws://') + window.location.host;
  }
  window.__HP_DEPLOY_CONFIG__ = {
    API_BASE: '$(escape_js "$api_base")',
    WS_BASE: wsBase
  };
})();
EOF

cat > /etc/nginx/conf.d/default.conf <<EOF
server {
    listen 80;
    server_name _;

    root /usr/share/nginx/html;
    index index.html;

    location /api/ {
        proxy_pass ${backend_url}/api/;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
    }

    location /ws/ {
        proxy_pass ${backend_url}/ws/;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host \$host;
        proxy_read_timeout 3600s;
    }

    location / {
        try_files \$uri \$uri/ /index.html;
    }
}
EOF
