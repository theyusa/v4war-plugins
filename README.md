# V4War Protocol Plugins (`theyusa/v4war-plugins`)

Official external protocol plugin APKs for **[V4War](https://github.com/theyusa/V4War)** — keeping specialized and third-party proxy engines modular, lightweight, and **F-Droid compatible** without bloating the main VPN APK.

All 7 plugins ship **multi-ABI native binaries** (`arm64-v8a`, `armeabi-v7a`, `x86_64`) compiled directly from upstream sources, expose a local `127.0.0.1:<port>` SOCKS5 tunnel managed on-demand by V4War's `PluginProcessGuard`, and support seamless **in-place OTA updates**.

---

## Supported Plugins (`v1.1.0`)

| Plugin | Package ID | Category | URI Schemes | Upstream Engine |
| :--- | :--- | :--- | :--- | :--- |
| **DNSTT** | `tr.theyusa.v4war.plugin.dnstt` | DNS Tunnel | `dnst://`, `dnstt://` | `dnstt-client` (Go DoH / DoT / UDP DNS tunnel) |
| **Juicity** | `tr.theyusa.v4war.plugin.juicity` | QUIC | `juicity://` | `juicity/juicity` `v0.5.0` |
| **Mieru** | `tr.theyusa.v4war.plugin.mieru` | TCP / UDP | `mieru://`, `mierus://` | `enfein/mieru/v3` `v3.41.0` |
| **NaiveProxy** | `tr.theyusa.v4war.plugin.naive` | HTTP/2 · HTTP/3 | `naive://`, `naive+https://`, `naive+quic://` | `klzgrad/naiveproxy` `v154.0.8037.49-5` |
| **MasterDNS** | `tr.theyusa.v4war.plugin.masterdns` | DNS Tunnel | `masterdns://`, `stormdns://` | `masterking32/MasterDnsVPN` `v2026.11.18` |
| **SlipNet** | `tr.theyusa.v4war.plugin.slipnet` | DNS Tunnel | `slipnet://`, `slipnet-enc://`, `slipnet-bundle-enc://` | `slipstream-rust` `v0.1.1` |
| **Tor** | `tr.theyusa.v4war.plugin.tor` | Anonymity Network | `tor://` | GuardianProject `tor-android` `0.4.9.18.1` (`Tor 0.4.9.18`) |

---

## Installation & OTA Updates

### In-App Installation (`V4War` OSS Flavor)
1. Open **V4War → Settings → Protocol Plugins**.
2. Tap **Get Plugin** (or **Update** when a newer version is published).
3. V4War downloads the APK directly from GitHub Releases, verifies its **file size, SHA-256 checksum, and package name** against `plugins-manifest.json`, and installs it either **silently via Shizuku** (when enabled) or through Android's **System PackageInstaller**.

> Importing a `juicity://`, `dnstt://`, `tor://`, `mieru://`, `naive://`, `slipnet://`, or `masterdns://` link when that plugin is not yet installed automatically navigates to **Protocol Plugins** and highlights the required plugin card.

### V4War 3.0.4 compatibility

Install each plugin once per Android user. V4War stable and debug builds share the same plugin APKs. If you installed V4War 3.0.3, update the app to 3.0.4 before updating plugins. The 1.2.2 release pipeline verifies each APK against the permanent plugin signing certificate before uploading it.

### Manual / F-Droid Flavor Installation
On the **F-Droid** flavor (`BuildConfig.IN_APP_UPDATER = false`), tapping **Get Plugin / Update** opens [GitHub Releases](https://github.com/theyusa/v4war-plugins/releases) in your browser so you can install the APK manually.

---

## Permanent Release Signing & Integrity

All release APKs are signed using the repository's **permanent release keystore** (v2/v3 APK signature scheme via `apksigner`):

- **Signer Certificate SHA-256:** `F8:4F:95:97:AE:B2:2D:B1:8D:7D:03:0D:F0:8B:3A:2F:76:4B:03:AE:A3:CF:C5:52:60:A7:19:FC:CD:B3:79:1D`
- Because every release is signed by the same permanent key, Android upgrades existing plugins **in place without uninstalling** or losing plugin permissions.
- Every release publishes both `SHA256SUMS.txt` and `plugins-manifest.json` (containing exact byte `size` and `sha256` per plugin APK).

---

## Architecture

Each APK bundles:
1. **`lib/<abi>/lib<id>.so`**: Minimal Go SPI launcher compiled with Android NDK (`arm64-v8a`, `armeabi-v7a`, `x86_64`) implementing V4War's `--listen`, `--uri`, `--config`, and `V4WAR_PLUGIN_*` interface.
2. **Real Native Engine** (`lib/<abi>/lib<id>_engine.so`, or embedded Go package for `mieru`): Executed via `syscall.Exec` under V4War's reference-counted `PluginProcessGuard`, exposing a loopback `127.0.0.1:<port>` SOCKS5 proxy only while needed.
3. **`AndroidManifest.xml` SPI Metadata**: Declares `tr.theyusa.v4war.plugin.PROTOCOL_TYPE`, `SCHEMES`, and `BINARY_NAME` so V4War discovers the plugin dynamically via `PackageManager` (`<queries>`).

---

## Building Locally

Requires **Go 1.25+**, **Rust** (`aarch64-linux-android`, `armv7-linux-androideabi`, `x86_64-linux-android`), **Android SDK Build-Tools 35 + NDK**, and **Python 3**:

```bash
chmod +x scripts/fetch-engines.sh scripts/build-plugin-apk.sh
./scripts/fetch-engines.sh all
./scripts/build-plugin-apk.sh tor 1.2.2 10202
python3 scripts/generate-manifest.py 1.2.2 plugins-v1.2.2 theyusa/v4war-plugins
```

To sign locally with the release key instead of the debug fallback key:

```bash
export PLUGIN_KEYSTORE_PATH=~/.android/v4war-plugins-release.jks
export PLUGIN_KEY_ALIAS=v4war-plugins
export PLUGIN_KEYSTORE_PASS=...
export PLUGIN_KEY_PASS=...
```
