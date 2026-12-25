#!/bin/bash
case "$(/usr/bin/uname -m)" in
  arm64) bin=./air-share-arm64 ;;
  x86_64) bin=./air-share-amd64 ;;
  *) echo "Unsupported Mac architecture"; exit 1 ;;
esac

exec "$bin" "$@"
