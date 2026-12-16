# V4War Protocol Plugins (`theyusa/v4war-plugins`)

Official external protocol plugin APKs for **[V4War](https://github.com/theyusa/V4War)** — keeping third-party and specialized protocol engines modular, lightweight, and **F-Droid compatible** without bloating the main VPN APK.

---

## Supported Plugins

| Plugin | Package ID | URI Schemes | Native Binary | Category |
| :--- | :--- | :--- | :--- | :--- |
| **DNSTT** | `tr.theyusa.v4war.plugin.dnstt` | `dnst://`, `dnstt://` | `libdnstt.so` | DNS Tunnel (`DoH` / `DoT` / `UDP`) |
| **Juicity** | `tr.theyusa.v4war.plugin.juicity` | `juicity://` | `libjuicity.so` | QUIC |
| **Mieru** | `tr.theyusa.v4war.plugin.mieru` | `mieru://`, `mierus://` | `libmieru.so` | TCP / UDP Multiplex |
| **NaiveProxy** | `tr.theyusa.v4war.plugin.naive` | `naive://`, `naive+https://`, `naive+quic://` | `libnaive.so` | HTTP/2 · HTTP/3 |
| **MasterDNS** | `tr.theyusa.v4war.plugin.masterdns` | `masterdns://`, `stormdns://` | `libmasterdns.so` | Multi-Resolver DNS Tunnel |
| **SlipNet** | `tr.theyusa.v4war.plugin.slipnet` | `slipnet://`, `slipnet-enc://`, `slipnet-bundle-enc://` | `libslipnet.so` | Slipstream DNS Tunnel |
| **Tor** | `tr.theyusa.v4war.plugin.tor` | `tor://` | `libtor.so` | Onion Routing |

---

## How V4War Discovers & Runs Plugins

1. **Android PackageManager Discovery (`ACTION_PROTOCOL_PLUGIN`):**
   Each plugin APK declares an exported `<provider>` with intent action `tr.theyusa.v4war.plugin.ACTION_PROTOCOL_PLUGIN` and metadata:
   - `tr.theyusa.v4war.plugin.protocol_type` (e.g. `dnstt`)
   - `tr.theyusa.v4war.plugin.schemes` (comma-separated, e.g. `dnst,dnstt`)
   - `tr.theyusa.v4war.plugin.binary_name` (e.g. `libdnstt.so`)
   - `android:extractNativeLibs="true"` so `lib/<abi>/lib<proto>.so` is executable from `nativeLibraryDir`.
2. **Automatic Process Lifecycle (`PluginProcessGuard`):**
   When you connect to a plugin profile in V4War:
   - V4War automatically launches the plugin's native executable from its `nativeLibraryDir` on loopback `127.0.0.1:<port>` (using profile `local_port`, protocol default from **Settings → Protocol Plugins → Settings**, or an ephemeral free port).
   - V4War excludes its own UID from Android `VpnService.Builder` whenever plugin binaries are running so plugin traffic bypasses the TUN loop safely.
   - Stopping VPN tears down every spawned plugin child process cleanly.
3. **Runtime Contract:**
   Binaries receive both CLI flags and JSON config:
   ```text
   <binary> --listen 127.0.0.1:<port> [--uri <link_uri>] --config <config.json>
   ```
   Alongside environment variables `V4WAR_PLUGIN_PORT`, `V4WAR_PLUGIN_PROTOCOL`, `V4WAR_PLUGIN_SERVER`, `V4WAR_PLUGIN_SERVER_PORT`, `V4WAR_PLUGIN_URI`, and `V4WAR_PLUGIN_EXTRA_CONFIG`.
4. **Update Discovery (`plugins-manifest.json`):**
   Each release attaches `plugins-manifest.json` mapping each `protocol_type` to its latest `version` and `downloadUrl`. V4War's **Protocol Plugins** screen checks this manifest automatically so installed plugins never show false updates.

---

## Building Locally

Requires **Go 1.23+** and **Android SDK Build-Tools 35.0.1** + **Platform android-35**:

```bash
chmod +x scripts/build-plugin-apk.sh
./scripts/build-plugin-apk.sh dnstt 1.0.0 100
```

Outputs signed universal multi-ABI (`arm64-v8a`, `armeabi-v7a`, `x86_64`) APK into `dist/`.
