#!/bin/bash
set -eu
cd "$(dirname "$0")"
echo "AB Chrome — загрузка настроек…"
exec ./abchrome-m1 -configured
