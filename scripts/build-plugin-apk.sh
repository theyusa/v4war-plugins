#!/usr/bin/env bash
set -euo pipefail

# Packages a single V4War external protocol plugin APK using Android SDK build-tools
# (aapt2 + zipalign + apksigner), compiling its Go SPI launcher and bundling the real
# upstream protocol engine binary under lib/<abi>/.
#
# Usage: ./scripts/build-plugin-apk.sh <plugin_id> [version] [version_code]

PLUGIN_ID="${1:?usage: build-plugin-apk.sh <plugin_id> [version] [version_code]}"
VERSION="${2:-$(python3 -c 'import json; d=json.load(open("plugins.json")); print(d["version"])')}"
VERSION_CODE="${3:-$(python3 -c 'import json; d=json.load(open("plugins.json")); print(d["versionCode"])')}"

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

META_JSON="$(python3 - "$PLUGIN_ID" <<'PY'
import json, sys
pid = sys.argv[1].strip().lower()
data = json.load(open("plugins.json"))
match = next((p for p in data["plugins"] if p["id"].lower() == pid), None)
if not match:
    sys.exit(f"Unknown plugin id: {pid}")
print(json.dumps(match))
PY
)"

PKG="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["package"])' "$META_JSON")"
LABEL="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["label"])' "$META_JSON")"
BINARY="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["binary"])' "$META_JSON")"
SCHEMES="$(python3 -c 'import json,sys; print(",".join(json.loads(sys.argv[1])["schemes"]))' "$META_JSON")"

SDK_DIR="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-/usr/local/lib/android/sdk}}"
BUILD_TOOLS_DIR="$(ls -d "$SDK_DIR"/build-tools/* 2>/dev/null | sort -V | tail -n 1)"
ANDROID_JAR="$(ls "$SDK_DIR"/platforms/android-*/android.jar 2>/dev/null | sort -V | tail -n 1)"
NDK_DIR="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-$(ls -d "$SDK_DIR"/ndk/* 2>/dev/null | sort -V | tail -n 1)}}"
NDK_BIN="$NDK_DIR/toolchains/llvm/prebuilt/linux-x86_64/bin"

AAPT2="$BUILD_TOOLS_DIR/aapt2"
ZIPALIGN="$BUILD_TOOLS_DIR/zipalign"
APKSIGNER="$BUILD_TOOLS_DIR/apksigner"

WORK_DIR="$ROOT_DIR/build/$PLUGIN_ID"
DIST_DIR="$ROOT_DIR/dist"
rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR/lib" "$DIST_DIR"

cat > "$WORK_DIR/AndroidManifest.xml" <<EOF
<?xml version="1.0" encoding="utf-8"?>
<manifest xmlns:android="http://schemas.android.com/apk/res/android"
    package="$PKG"
    android:versionCode="$VERSION_CODE"
    android:versionName="$VERSION">
    <uses-sdk android:minSdkVersion="24" android:targetSdkVersion="35" />
    <application
        android:hasCode="false"
        android:label="$LABEL"
        android:extractNativeLibs="true">
        <provider
            android:name="android.content.ContentProvider"
            android:authorities="$PKG.plugin"
            android:exported="true">
            <intent-filter>
                <action android:name="tr.theyusa.v4war.plugin.ACTION_PROTOCOL_PLUGIN" />
            </intent-filter>
            <meta-data
                android:name="tr.theyusa.v4war.plugin.protocol_type"
                android:value="$PLUGIN_ID" />
            <meta-data
                android:name="tr.theyusa.v4war.plugin.schemes"
                android:value="$SCHEMES" />
            <meta-data
                android:name="tr.theyusa.v4war.plugin.binary_name"
                android:value="$BINARY" />
        </provider>
    </application>
</manifest>
EOF

"$AAPT2" link -I "$ANDROID_JAR" --manifest "$WORK_DIR/AndroidManifest.xml" -o "$WORK_DIR/unaligned.apk"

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

if [[ "$PLUGIN_ID" == "mieru" ]]; then
  GO_BUILD_DIR="$ROOT_DIR/native/mieru"
  (cd "$GO_BUILD_DIR" && go mod tidy)
else
  GO_BUILD_DIR="$ROOT_DIR/native"
fi

for ABI in arm64-v8a armeabi-v7a x86_64; do
  mkdir -p "$WORK_DIR/lib/$ABI"
  OUT_SO="$WORK_DIR/lib/$ABI/$BINARY"
  GOARCH="${ABI_GOARCH[$ABI]}"
  CC_BIN="${ABI_CC[$ABI]}"
  GOARM_VAL=""
  if [[ "$GOARCH" == "arm" ]]; then GOARM_VAL="7"; fi
  (
    cd "$GO_BUILD_DIR"
    export CGO_ENABLED=1 CC="$CC_BIN" GOOS=android GOARCH="$GOARCH"
    if [[ -n "$GOARM_VAL" ]]; then export GOARM="$GOARM_VAL"; fi
    if [[ "$PLUGIN_ID" == "mieru" ]]; then
      go build -trimpath -ldflags="-s -w" -o "$OUT_SO" .
    else
      go build -trimpath -ldflags="-s -w" -o "$OUT_SO" "./$PLUGIN_ID"
    fi
  )
  chmod 0755 "$OUT_SO"

  ENGINE_SO="$ROOT_DIR/engines/$PLUGIN_ID/$ABI/lib${PLUGIN_ID}_engine.so"
  if [[ -f "$ENGINE_SO" ]]; then
    cp "$ENGINE_SO" "$WORK_DIR/lib/$ABI/lib${PLUGIN_ID}_engine.so"
    chmod 0755 "$WORK_DIR/lib/$ABI/lib${PLUGIN_ID}_engine.so"
  fi
done

(
  cd "$WORK_DIR"
  zip -q -r unaligned.apk lib
)

"$ZIPALIGN" -f 4 "$WORK_DIR/unaligned.apk" "$WORK_DIR/aligned.apk"

KEYSTORE="${PLUGIN_KEYSTORE_PATH:-$HOME/.android/debug.keystore}"
KS_PASS="${PLUGIN_KEYSTORE_PASS:-android}"
KS_ALIAS="${PLUGIN_KEY_ALIAS:-androiddebugkey}"
KEY_PASS="${PLUGIN_KEY_PASS:-android}"

if [[ "${VERIFY_PLUGIN_RELEASE:-0}" == 1 && ! -s "${PLUGIN_KEYSTORE_PATH:-}" ]]; then
  echo "Missing permanent plugin keystore" >&2
  exit 1
fi

if [[ ! -f "$KEYSTORE" ]]; then
  mkdir -p "$(dirname "$KEYSTORE")"
  keytool -genkeypair -v -keystore "$KEYSTORE" \
    -storepass "$KS_PASS" -alias "$KS_ALIAS" -keypass "$KEY_PASS" \
    -keyalg RSA -keysize 2048 -validity 10000 \
    -dname "CN=V4War Plugins, O=V4War, C=TR" >/dev/null 2>&1
fi

OUT_APK="$DIST_DIR/v4war-plugin-$PLUGIN_ID-$VERSION.apk"
"$APKSIGNER" sign \
  --ks "$KEYSTORE" \
  --ks-pass "pass:$KS_PASS" \
  --ks-key-alias "$KS_ALIAS" \
  --key-pass "pass:$KEY_PASS" \
  --out "$OUT_APK" \
  "$WORK_DIR/aligned.apk"

if [[ "${VERIFY_PLUGIN_RELEASE:-0}" == 1 ]]; then
  expected="f84f9597aeb22db18d7d030df08b3a2f764b03aea3cfc55260a719fccdb3791d"
  actual=$("$APKSIGNER" verify --print-certs "$OUT_APK" | awk '/^Signer .* certificate SHA-256 digest:/ { print tolower($NF) }' | sort -u)
  if [[ "$actual" != "$expected" ]]; then
    echo "Unexpected signing certificate for $PLUGIN_ID: ${actual:-no digest found}" >&2
    exit 1
  fi
  echo "Verified release signer for $PLUGIN_ID"
fi

rm -f "$DIST_DIR"/*.idsig
echo "Built $OUT_APK"
