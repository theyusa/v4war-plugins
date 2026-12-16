#!/usr/bin/env bash
set -euo pipefail

# Fetches / compiles real upstream native protocol engines for Android
# (arm64-v8a, armeabi-v7a, x86_64) into engines/<id>/<abi>/lib<id>_engine.so.
# Usage: ./scripts/fetch-engines.sh [all|<id>...]

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
ENGINES_DIR="$ROOT_DIR/engines"
SRC_DIR="$ROOT_DIR/.upstream"
mkdir -p "$ENGINES_DIR" "$SRC_DIR"

SDK_DIR="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-/usr/local/lib/android/sdk}}"
NDK_DIR="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-$(ls -d "$SDK_DIR"/ndk/* 2>/dev/null | sort -V | tail -n 1)}}"
NDK_BIN="$NDK_DIR/toolchains/llvm/prebuilt/linux-x86_64/bin"

declare -A ABI_GOARCH=(
  ["arm64-v8a"]="arm64"
  ["armeabi-v7a"]="arm"
  ["x86_64"]="amd64"
)
declare -A ABI_CC=(
  ["arm64-v8a"]="$NDK_BIN/aarch64-linux-android24-clang"
  ["armeabi-v7a"]="$NDK_BIN/armv7a-linux-androideabi24-clang"
  ["x86_64"]="$NDK_BIN/x86_64-linux-android24-clang"
)
declare -A ABI_RUST=(
  ["arm64-v8a"]="aarch64-linux-android"
  ["armeabi-v7a"]="armv7-linux-androideabi"
  ["x86_64"]="x86_64-linux-android"
)

build_go_engine() {
  local id="$1"
  local repo_url="$2"
  local ref="$3"
  local pkg_path="$4"
  local clone_dir="$SRC_DIR/$id"

  echo "=== Building Go engine: $id ($ref) ==="
  rm -rf "$clone_dir"
  if [[ -n "$ref" ]]; then
    git clone --depth 1 --branch "$ref" "$repo_url" "$clone_dir"
  else
    git clone --depth 1 "$repo_url" "$clone_dir"
  fi
  for ABI in arm64-v8a armeabi-v7a x86_64; do
    mkdir -p "$ENGINES_DIR/$id/$ABI"
    (
      cd "$clone_dir"
      export CGO_ENABLED=1 CC="${ABI_CC[$ABI]}" GOOS=android GOARCH="${ABI_GOARCH[$ABI]}"
      if [[ "${ABI_GOARCH[$ABI]}" == "arm" ]]; then export GOARM=7; fi
      go build -trimpath -ldflags="-s -w" -o "$ENGINES_DIR/$id/$ABI/lib${id}_engine.so" "$pkg_path"
    )
    chmod 0755 "$ENGINES_DIR/$id/$ABI/lib${id}_engine.so"
  done
}

fetch_tor() {
  local ver="0.4.9.18.1"
  local aar="$SRC_DIR/tor-android-$ver.aar"
  echo "=== Fetching GuardianProject Tor Android $ver ==="
  curl -fSL --retry 5 -o "$aar" \
    "https://repo1.maven.org/maven2/info/guardianproject/tor-android/$ver/tor-android-$ver.aar"
  local ext="$SRC_DIR/tor-ext"
  rm -rf "$ext"
  unzip -q "$aar" "jni/*" -d "$ext"
  for ABI in arm64-v8a armeabi-v7a x86_64; do
    mkdir -p "$ENGINES_DIR/tor/$ABI"
    cp "$ext/jni/$ABI/libtor.so" "$ENGINES_DIR/tor/$ABI/libtor_engine.so"
    chmod 0755 "$ENGINES_DIR/tor/$ABI/libtor_engine.so"
  done
}

fetch_naive() {
  local tag="v154.0.8037.49-5"
  echo "=== Fetching NaiveProxy $tag Android executables ==="
  for ABI in arm64-v8a armeabi-v7a x86_64; do
    local apk="$SRC_DIR/naive-$ABI.apk"
    local ext="$SRC_DIR/naive-ext-$ABI"
    rm -rf "$ext"
    curl -fSL --retry 5 -o "$apk" \
      "https://github.com/klzgrad/naiveproxy/releases/download/$tag/naiveproxy-plugin-$tag-$ABI.apk"
    unzip -q "$apk" "lib/$ABI/libnaive.so" -d "$ext"
    mkdir -p "$ENGINES_DIR/naive/$ABI"
    cp "$ext/lib/$ABI/libnaive.so" "$ENGINES_DIR/naive/$ABI/libnaive_engine.so"
    chmod 0755 "$ENGINES_DIR/naive/$ABI/libnaive_engine.so"
  done
}

build_slipnet() {
  local tag="v0.1.1"
  local clone_dir="$SRC_DIR/slipstream-rust"
  local ssl_dir="${OPENSSL_ANDROID_DIR:-$HOME/android-openssl/android-ssl}"
  echo "=== Building Slipstream-Rust ($tag) for Android ==="
  "$ROOT_DIR/scripts/build-openssl-android.sh"
  rm -rf "$clone_dir"
  git clone --depth 1 --recursive --branch "$tag" "https://github.com/Mygod/slipstream-rust.git" "$clone_dir"
  export PATH="$NDK_BIN:$PATH"
  export ANDROID_NDK_ROOT="$NDK_DIR"
  export ANDROID_NDK_HOME="$NDK_DIR"
  export ANDROID_PLATFORM=24
  export OPENSSL_NO_VENDOR=1
  export OPENSSL_STATIC=1
  export OPENSSL_USE_STATIC_LIBS=TRUE

  export CC_aarch64_linux_android="$NDK_BIN/aarch64-linux-android24-clang"
  export AR_aarch64_linux_android="$NDK_BIN/llvm-ar"
  export RANLIB_aarch64_linux_android="$NDK_BIN/llvm-ranlib"
  export CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER="$NDK_BIN/aarch64-linux-android24-clang"

  export CC_armv7_linux_androideabi="$NDK_BIN/armv7a-linux-androideabi24-clang"
  export AR_armv7_linux_androideabi="$NDK_BIN/llvm-ar"
  export RANLIB_armv7_linux_androideabi="$NDK_BIN/llvm-ranlib"
  export CARGO_TARGET_ARMV7_LINUX_ANDROIDEABI_LINKER="$NDK_BIN/armv7a-linux-androideabi24-clang"

  export CC_x86_64_linux_android="$NDK_BIN/x86_64-linux-android24-clang"
  export AR_x86_64_linux_android="$NDK_BIN/llvm-ar"
  export RANLIB_x86_64_linux_android="$NDK_BIN/llvm-ranlib"
  export CARGO_TARGET_X86_64_LINUX_ANDROID_LINKER="$NDK_BIN/x86_64-linux-android24-clang"

  for ABI in arm64-v8a armeabi-v7a x86_64; do
    local target="${ABI_RUST[$ABI]}"
    local abi_ssl="$ssl_dir/$ABI"
    (
      cd "$clone_dir"
      rm -rf "$clone_dir/.picoquic-build"
      export ANDROID_ABI="$ABI"
      export RUST_ANDROID_GRADLE_CC="${ABI_CC[$ABI]}"
      export RUST_ANDROID_GRADLE_AR="$NDK_BIN/llvm-ar"
      export OPENSSL_ROOT_DIR="$abi_ssl"
      export OPENSSL_INCLUDE_DIR="$abi_ssl/include"
      export OPENSSL_LIB_DIR="$abi_ssl/lib"
      export OPENSSL_SSL_LIBRARY="$abi_ssl/lib/libssl.a"
      export OPENSSL_CRYPTO_LIBRARY="$abi_ssl/lib/libcrypto.a"
      cargo build --release --target "$target" -p slipstream-client --features openssl-static,picoquic-minimal-build
    )
    mkdir -p "$ENGINES_DIR/slipnet/$ABI"
    cp "$clone_dir/target/$target/release/slipstream-client" "$ENGINES_DIR/slipnet/$ABI/libslipnet_engine.so"
    "$NDK_BIN/llvm-strip" --strip-unneeded "$ENGINES_DIR/slipnet/$ABI/libslipnet_engine.so" || true
    chmod 0755 "$ENGINES_DIR/slipnet/$ABI/libslipnet_engine.so"
  done
}

TARGETS=("$@")
if [[ ${#TARGETS[@]} -eq 0 || "${TARGETS[0]}" == "all" ]]; then
  TARGETS=(tor juicity dnstt masterdns naive slipnet)
fi

for T in "${TARGETS[@]}"; do
  case "$T" in
    tor)       fetch_tor ;;
    juicity)   build_go_engine juicity "https://github.com/juicity/juicity.git" "v0.5.0" "./cmd/client" ;;
    dnstt)     build_go_engine dnstt "https://github.com/Mygod/dnstt.git" "" "./dnstt-client" ;;
    masterdns) build_go_engine masterdns "https://github.com/masterking32/MasterDnsVPN.git" "v2026.11.18.210322-7198b45" "./cmd/client" ;;
    naive)     fetch_naive ;;
    slipnet)   build_slipnet ;;
    mieru)     echo "=== Mieru embeds github.com/enfein/mieru/v3 directly into libmieru.so ===" ;;
    *)         echo "Unknown engine target: $T" >&2; exit 1 ;;
  esac
done
