#!/usr/bin/env bash
set -euo pipefail

# Builds static OpenSSL 3.0.15 for Android arm64-v8a, armeabi-v7a, x86_64 (required by slipstream/picoquic).
OPENSSL_VERSION="${OPENSSL_VERSION:-3.0.15}"
OUTPUT_DIR="${OUTPUT_DIR:-$HOME/android-openssl/android-ssl}"
ANDROID_API=24

SDK_DIR="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-/usr/local/lib/android/sdk}}"
NDK_DIR="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-$(ls -d "$SDK_DIR"/ndk/* 2>/dev/null | sort -V | tail -n 1)}}"
TOOLCHAIN="$NDK_DIR/toolchains/llvm/prebuilt/linux-x86_64"

if [[ -f "$OUTPUT_DIR/arm64-v8a/lib/libcrypto.a" && -f "$OUTPUT_DIR/armeabi-v7a/lib/libcrypto.a" && -f "$OUTPUT_DIR/x86_64/lib/libcrypto.a" ]]; then
  echo "Cached Android OpenSSL found in $OUTPUT_DIR"
  exit 0
fi

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT
cd "$WORK_DIR"
curl -fSL --retry 5 -o "openssl-${OPENSSL_VERSION}.tar.gz" "https://www.openssl.org/source/openssl-${OPENSSL_VERSION}.tar.gz"
tar xzf "openssl-${OPENSSL_VERSION}.tar.gz"
cd "openssl-${OPENSSL_VERSION}"

export ANDROID_NDK_ROOT="$NDK_DIR"
export PATH="$TOOLCHAIN/bin:$PATH"

build_one() {
  local ABI="$1"
  local TARGET="$2"
  local OUT="$OUTPUT_DIR/$ABI"
  echo "=== Building OpenSSL $OPENSSL_VERSION for $ABI ==="
  make distclean >/dev/null 2>&1 || true
  rm -rf "$OUT"
  mkdir -p "$OUT"
  ./Configure "$TARGET" \
    -D__ANDROID_API__="$ANDROID_API" \
    --prefix=/usr/local \
    --openssldir=/etc/ssl \
    --libdir=lib \
    no-shared \
    no-tests \
    no-ui-console >/dev/null
  make -j"$(nproc 2>/dev/null || echo 4)" >/dev/null
  make install_sw DESTDIR="$WORK_DIR/dest-$ABI" >/dev/null
  mkdir -p "$OUT/lib" "$OUT/include"
  cp -rp "$WORK_DIR/dest-$ABI/usr/local/include/." "$OUT/include/"
  find "$WORK_DIR/dest-$ABI/usr/local/lib" -name "*.a" -exec cp {} "$OUT/lib/" \;
}

build_one "arm64-v8a" "android-arm64"
build_one "armeabi-v7a" "android-arm"
build_one "x86_64" "android-x86_64"
echo "Android OpenSSL ready in $OUTPUT_DIR"
