#!/bin/sh

cat > /app/dist/__env.js << EOF
window.__ENV__ = {
  BK_API_URL: "${BK_API_URL:-}",
  BK_LOGIN_URL: "${BK_LOGIN_URL:-}",
  BK_LOGIN_CALLBACK_URL: "${BK_LOGIN_CALLBACK_URL:-}",
  BK_ENABLE_LOGIN: "${BK_ENABLE_LOGIN:-}",
  BK_USER_WEB_URL: "${BK_USER_WEB_URL:-}"
};
EOF

exec serve -s dist -l 3000
