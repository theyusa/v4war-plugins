# V4War Protocol Plugins (`theyusa/v4war-plugins`)

Official external protocol plugin APKs for **[V4War](https://github.com/theyusa/V4War)** — keeping third-party and specialized protocol engines modular, lightweight, and **F-Droid compatible** without bloating the main VPN APK.

---

## Supported Plugins (`v1.1.0`)

| Plugin | Package ID | URI Schemes | Upstream Engine |
| :--- | :--- | :--- | :--- |
| **DNSTT** | `tr.theyusa.v4war.plugin.dnstt` | `dnst://`, `dnstt://` | `dnstt-client` (Go DoH/DoT/UDP DNS tunnel) |
| **Juicity** | `tr.theyusa.v4war.plugin.juicity` | `juicity://` | `juicity/juicity` `v0.5.0` |
| **Mieru** | `tr.theyusa.v4war.plugin.mieru` | `mieru://`, `mierus://` | `enfein/mieru/v3` `v3.41.0` |
| **NaiveProxy** | `tr.theyusa.v4war.plugin.naive` | `naive://`, `naive+https://`, `naive+quic://` | `klzgrad/naiveproxy` `v154.0.8037.49-5` |
| **MasterDNS** | `tr.theyusa.v4war.plugin.masterdns` | `masterdns://`, `stormdns://` | `masterking32/MasterDnsVPN` `v2026.11.18` |
| **SlipNet** | `tr.theyusa.v4war.plugin.slipnet` | `slipnet://`, `slipnet-enc://`, `slipnet-bundle-enc://` | `slipstream-rust` `v0.1.1` |
| **Tor** | `tr.theyusa.v4war.plugin.tor` | `tor://` | GuardianProject `tor-android` `0.4.9.18.1` (`Tor 0.4.9.18`) |

---

## Architecture

Each APK bundles:
1. **`lib/<abi>/lib<id>.so`**: A small Go SPI launcher compiled with Android NDK (`arm64-v8a`, `armeabi-v7a`, `x86_64`) implementing V4War's `--listen`, `--uri`, `--config`, and `V4WAR_PLUGIN_*` interface.
2. **Real Protocol Engine** (`lib/<abi>/lib<id>_engine.so`, or directly embedded in `libmieru.so`): Executed via `syscall.Exec` (single process under V4War's `PluginProcessGuard`) or embedded in-process, exposing a genuine loopback SOCKS5 proxy bound to `127.0.0.1:<port>`.
3. **`plugins-manifest.json`**: Attached to every GitHub Release so V4War automatically detects new plugin versions (`Update · vX.Y.Z`) with zero hardcoded version assumptions.

---

## Building Locally

Requires **Go 1.25+**, **Rust** (with `aarch64-linux-android`, `armv7-linux-androideabi`, `x86_64-linux-android`), and **Android SDK Build-Tools 35 + NDK**:

```bash
chmod +x scripts/fetch-engines.sh scripts/build-plugin-apk.sh
./scripts/fetch-engines.sh all
./scripts/build-plugin-apk.sh tor 1.1.0 11000
```
