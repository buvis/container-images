#!/usr/bin/env bash
set -e

PHP_VERSION=$(php -v | head -n 1 | tail -n 1 | cut -d " " -f 2 | cut -c 1-3)

"/usr/sbin/php-fpm${PHP_VERSION}" --daemonize
exec /usr/sbin/nginx -g 'daemon off;'
