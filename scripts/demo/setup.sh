#!/bin/sh
# Makes a made-up nginx in /etc/nginx for the ngxsee demo and starts it.
# Run as root on a throwaway machine or container only: it replaces /etc/nginx.
set -eu
nginx -s stop 2>/dev/null || true
rm -rf /etc/nginx/sites-enabled /etc/nginx/sites-available /etc/nginx/ssl /etc/nginx/conf.d
mkdir -p /etc/nginx/sites-enabled /etc/nginx/sites-available /etc/nginx/ssl /var/www/blog /var/www/wiki /var/log/nginx
cert() { # name days
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days "$2" \
    -subj "/CN=$1" -addext "subjectAltName=DNS:$1" \
    -keyout "/etc/nginx/ssl/$3.key" -out "/etc/nginx/ssl/$3.crt" 2>/dev/null
}
cert shop.example.com 74 shop
cert api.example.com 21 api
cert wiki.example.com 203 wiki
cert git.example.com 58 git
cert blog.example.com 6 blog
cert blog.example.com 90 blog-renewed   # put in place during the demo
cert staging.example.com 45 staging
cat > /etc/nginx/nginx.conf <<'C'
user www-data;
worker_processes 1;
pid /run/nginx.pid;
events { worker_connections 64; }
http {
  access_log /var/log/nginx/access.log;
  error_log /var/log/nginx/error.log;
  upstream shop { server 127.0.0.1:3000; server 127.0.0.1:3001; }
  include /etc/nginx/sites-enabled/*;
}
C
site() { # file body
  printf '%s\n' "$2" > "/etc/nginx/sites-available/$1"
}
site default 'server { listen 127.0.0.1:80 default_server; server_name _; root /var/www/html; }'
site shop 'server { listen 127.0.0.1:443 ssl; server_name shop.example.com; ssl_certificate /etc/nginx/ssl/shop.crt; ssl_certificate_key /etc/nginx/ssl/shop.key; location / { proxy_pass http://shop; } }'
site api 'server { listen 127.0.0.1:443 ssl; server_name api.example.com; ssl_certificate /etc/nginx/ssl/api.crt; ssl_certificate_key /etc/nginx/ssl/api.key; location / { proxy_pass http://127.0.0.1:8080; } }'
site wiki 'server { listen 127.0.0.1:443 ssl; server_name wiki.example.com; ssl_certificate /etc/nginx/ssl/wiki.crt; ssl_certificate_key /etc/nginx/ssl/wiki.key; root /var/www/wiki; }'
site git 'server { listen 127.0.0.1:443 ssl; server_name git.example.com; ssl_certificate /etc/nginx/ssl/git.crt; ssl_certificate_key /etc/nginx/ssl/git.key; location / { proxy_pass http://127.0.0.1:3080; } }'
site blog 'server { listen 127.0.0.1:443 ssl; server_name blog.example.com; ssl_certificate /etc/nginx/ssl/blog.crt; ssl_certificate_key /etc/nginx/ssl/blog.key; root /var/www/blog; }'
site staging 'server { listen 127.0.0.1:8443 ssl; server_name staging.example.com; ssl_certificate /etc/nginx/ssl/staging.crt; ssl_certificate_key /etc/nginx/ssl/staging.key; location / { proxy_pass http://127.0.0.1:4000; } }'
for s in default shop api wiki git blog; do ln -s /etc/nginx/sites-available/$s /etc/nginx/sites-enabled/$s; done
nginx -t
nginx
