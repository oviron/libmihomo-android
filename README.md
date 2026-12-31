<div align="center">

# libmihomo-android

**Standalone Android JNI library embedding `mihomo` (`libclash.so`, 16 KB page-aligned) with a Kotlin facade.**

**English** · [Русский](README.ru.md)

<p>
  <a href="https://github.com/oviron/libmihomo-android/releases"><img src="https://img.shields.io/github/v/release/oviron/libmihomo-android?include_prereleases&style=flat-square&color=FF6B00&logo=github" alt="Latest Release"></a>
  <a href="https://github.com/oviron/libmihomo-android/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/oviron/libmihomo-android/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=CI" alt="CI Status"></a>
  <a href="https://github.com/oviron/libmihomo-android/releases"><img src="https://img.shields.io/badge/Android-API%2021%2B%20%C2%B7%2016%20KB%20aligned-3DDC84?style=flat-square&logo=android&logoColor=white" alt="Android API 21+ 16 KB aligned"></a>
  <a href="https://github.com/MetaCubeX/mihomo"><img src="https://img.shields.io/badge/mihomo-v1.19.36-162B3D?style=flat-square" alt="mihomo v1.19.36"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/oviron/libmihomo-android?style=flat-square&color=2B6CB0" alt="GPL-3.0 License"></a>
</p>

<p>
  <a href="#whats-in-each-release">Releases &amp; Verification</a> ·
  <a href="#core">Core</a> ·
  <a href="#integration">Integration</a> ·
  <a href="#api-reference">API</a> ·
  <a href="#building-from-source">Build</a> ·
  <a href="#flint-ecosystem">Ecosystem</a>
</p>

</div>

---

Drop the `.aar` into any Android app that needs a configurable proxy core (VPN clients, network testing, traffic shaping) without forking ClashMetaForAndroid or maintaining your own cgo build pipeline.

The Kotlin facade exposes a small, typed API around mihomo's Go `//export` boundary plus lambda-friendly overloads for Kotlin code. It does not bake in proxy presets, routing strategies, or opinionated defaults; those belong to the host app.

**Why this repo exists:** ClashMetaForAndroid uses an in-tree cgo bridge consumed only by its own APK, KaringX's `libclash-vpn-service` is closed-source ([issue #350](https://github.com/KaringX/karing/issues/350)), and [AndroidLibV2rayLite](https://github.com/2dust/AndroidLibV2rayLite) wraps v2ray rather than mihomo. This library was extracted from [oviron/flint-android](https://github.com/oviron/flint-android) (originally forked from FlClash) so any GPL-3.0 Android client can consume the same signed `.aar`.

## Core

Each release embeds **[oviron/mihomo](https://github.com/oviron/mihomo)**: a release of [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) plus current browser TLS fingerprints (Firefox 158, Chrome 155) and fixes of interoperability with Xray-core 26.12.31 servers, each of them described in its [FORK.md](https://github.com/oviron/mihomo/blob/compat/FORK.md). A profile written for upstream mihomo works unchanged.

A release is tagged `v<mihomo>-flint.<n>`: the upstream version of mihomo, then our build on it.

## What's in each release

Each `v*` tag attaches five files to its GitHub Release:

| File | Description |
| :--- | :--- |
| `libmihomo-android-<tag>.aar` | Android library, all three ABIs (`arm64-v8a`, `armeabi-v7a`, `x86_64`) plus the Kotlin facade |
| `libmihomo-android-<tag>.aar.sha256` | SHA-256 checksum |
| `libmihomo-android-<tag>.aar.sig` | Hybrid Ed25519 + ML-DSA-65 (FIPS 204) detached signature |
| `libmihomo-android-<tag>.aar.asc` | GPG detached signature (kept for transition compatibility) |
| `libmihomo-android-<tag>.metadata.json` | Machine-readable manifest: bundled mihomo version, `bridgeABI`, ABIs, AAR SHA-256 |

Verify before consuming:

```sh
sha256sum -c libmihomo-android-<tag>.aar.sha256

# Hybrid post-quantum signature (Ed25519 + ML-DSA-65; requires Go 1.27+)
(cd tools/sign-aar && go run . -verify -pub ../../oviron-signing-hybrid.pub /path/to/libmihomo-android-<tag>.aar)

# OpenPGP signature (transition compatibility; one-time key import)
gpg --import oviron-signing.pub.asc
gpg --verify libmihomo-android-<tag>.aar.asc libmihomo-android-<tag>.aar
# Expected: Good signature from "oviron <awdonkin@gmail.com>"
```

Public key fingerprint (OpenPGP): `1139 C91B 6525 883E 6783 DCF0 4A94 DA48 8A4C 5033`. Cross-check against the maintainer's GitHub profile (`https://github.com/oviron`) or `keys.openpgp.org` before trusting it.

<details>
<summary><b>Version matrix</b></summary>

| Wrapper | mihomo core | `bridgeABI` |
| :--- | :--- | :---: |
| `v1.19.36-flint.4` | `v1.19.36-flint.4` | 4 |
| `v1.19.36-flint.3` | `v1.19.36-flint.3` | 4 |
| `v1.19.36-flint.2` | `v1.19.36-flint.1` | 4 |
| `v1.19.36-flint.1` | `v1.19.36-flint.1` | 4 |
| `v0.3.23` | `v1.19.36` | 4 |
| `v0.3.22` – `v0.3.21` | `v1.19.35` | 4 |
| `v0.3.20` – `v0.3.17` | `v1.19.34` | 4 |
| `v0.3.16` – `v0.3.14` | `v1.19.34` | 3 |
| `v0.3.13` – `v0.3.12` | `v1.19.33` | 3 |
| `v0.3.11` – `v0.3.6` | `v1.19.32` | 3 |
| `v0.3.5` – `v0.3.4` | `v1.19.31` | 3 |
| `v0.3.3` | `v1.19.30` | 3 |
| `v0.3.2` | `v1.19.29` | 3 |
| `v0.3.1` | `v1.19.28` | 3 |
| `v0.3.0` | `v1.19.27` | 3 |
| `v0.2.0` | `v1.19.27` | 2 |
| `v0.1.5` | `v1.19.27` | 1 |
| `v0.1.4` | `v1.19.26` | 1 |
| `v0.1.3` | `v1.19.25` | 1 |
| `v0.1.2` | `v1.19.24` | 1 |

Up to `v0.3.23` the wrapper had versions of its own and embedded upstream mihomo. Its prereleases `v0.3.x-compat.N` and `v0.3.x-full.N` embedded two builds of oviron/mihomo; `compat` is what every release embeds now, `full` ended with `v0.3.23-full.3`.

</details>

## What's inside the `.aar`

Two native libraries per ABI plus a small Kotlin facade:

- **`libclash.so`** — mihomo Go binary built with `-buildmode=c-shared` (~40 MB per ABI), exporting the 11 `//export` bridge functions (`DT_SONAME libclash.so`).
- **`libmihomo-jni.so`** — C++ shim (~14 KB per ABI) translating each `Clash` `external fun` into the matching Go export, with `JNI_OnLoad` wiring callback function pointers.
- **`classes.jar`** — `Clash` (singleton facade), `TunInterface` (VPN `protect` + process resolver hooks), `InvokeInterface` (async result callback).

## Requirements

- **minSdk 21** (Android 5.0+). Built with `-DANDROID_PLATFORM=android-21`.
- **AGP 8.5.1+** in the host APK for 16 KB page alignment on Android 15+. Native `.so` libraries in this `.aar` are 16 KB-aligned with NDK 28.
- **Kotlin 2.2+** in the host app.
- **ABIs:** `arm64-v8a`, `armeabi-v7a`, `x86_64` (no 32-bit `x86`).

## Integration

### Gradle (file dependency)

Pin an exact release version, download it during build, and add it as a file dependency (see `MAINTENANCE.md` for SHA-256 + GPG verification at build time):

```kotlin
// app/build.gradle.kts
val mihomoVersion = "1.19.36-flint.4"
val mihomoAar = layout.buildDirectory.file("libs/libmihomo-android-v$mihomoVersion.aar")

val downloadMihomo = tasks.register("downloadMihomo") {
    inputs.property("mihomoVersion", mihomoVersion)
    outputs.file(mihomoAar)
    doLast {
        val target = mihomoAar.get().asFile
        target.parentFile.mkdirs()
        val url = "https://github.com/oviron/libmihomo-android/releases/download/v$mihomoVersion/libmihomo-android-v$mihomoVersion.aar"
        target.outputStream().use { out ->
            uri(url).toURL().openStream().use { it.copyTo(out) }
        }
    }
}

dependencies {
    implementation(files(mihomoAar).builtBy(downloadMihomo))
}
```

### Usage from Kotlin

`Clash` does not load its native libraries automatically. The host app chooses *when* and *from where* to load, enabling runtime core swaps (extract another `.aar`'s `jni/<abi>/` directory and pass that path).

```kotlin
import android.os.Build
import io.github.oviron.libmihomo.Clash
import io.github.oviron.libmihomo.TunInterface

// 1. Load once per process (default: APK nativeLibraryDir).
Clash.load(context.applicationInfo.nativeLibraryDir)

// 2. Verify ABI compatibility.
require(Clash.bridgeABI() == Clash.EXPECTED_BRIDGE_ABI) {
    "Loaded libclash.so reports ABI ${Clash.bridgeABI()}, expected ${Clash.EXPECTED_BRIDGE_ABI}"
}

// 3. Write the profile to <home-dir>/config.yaml, then initialize mihomo and
//    apply it in one call. "memory-limit-mb" (optional) sets the Go runtime's
//    soft memory limit; 0 or absent leaves it unchanged.
Clash.quickSetup(
    initParams = """{"home-dir": "${context.filesDir}", "version": ${Build.VERSION.SDK_INT}, "memory-limit-mb": 0}""",
    setupParams = """{"selected-map": {}}""",
) { result ->
    if (!result.isNullOrEmpty()) Log.e(TAG, "quickSetup failed: $result")
}

// 4. Implement TunInterface on your VpnService.
class MyVpnService : android.net.VpnService(), TunInterface {
    override fun protect(fd: Int) { super.protect(fd) }
    override fun resolverProcess(
        protocol: Int, source: String, target: String, uid: Int,
    ): String = ""
}

// 5. Hand over the detached TUN fd (do not close ParcelFileDescriptor yourself).
//    Start it only after quickSetup succeeded; null means the TUN runs.
val tunFd = builder.establish()!!.detachFd()
val tunError = Clash.startTUN(
    fd = tunFd,
    cb = myVpnService,
    device = "my-vpn-app",
    stack = "system",          // "system" | "gvisor" | "mixed" | "mips"
    address = "172.19.0.1/30",
    dns = "1.1.1.1,1.0.0.1",
    mtu = 1400,                // <=0 falls back to 9000
)
if (tunError != null) Log.e(TAG, "TUN not started: $tunError") // fd is already closed

// 6. Subscribe to push events (connections, logs, traffic).
Clash.setEventListener { event -> /* JSON payload; see action.go */ }

// 7. Stop before tearing down VpnService.
Clash.stopTun()
```

### Threading & Lifecycle

- Every `Clash.*` call returns immediately; Go work executes on goroutines.
- Callbacks (`TunInterface.protect`, `TunInterface.resolverProcess`, `InvokeInterface.onResult`) run on Go worker threads attached to the JVM — never block them with slow I/O.
- `Clash.load` must succeed before any other method; other methods call `Clash.assertReady()` and throw `IllegalStateException` otherwise.
- Full production reference consumer: **[oviron/flint-android](https://github.com/oviron/flint-android)**.

## API Reference

| Method | Effect |
| :--- | :--- |
| `load(nativeLibDir)` | Loads `libclash.so` + `libmihomo-jni.so` from `nativeLibDir`. Must be called once first. |
| `isLoaded(): Boolean` | Returns `true` once `load` has succeeded. |
| `assertReady()` | Throws `IllegalStateException` if `load` failed or was never called. |
| `bridgeABI(): Int` | Native boundary ABI version; compare against `EXPECTED_BRIDGE_ABI`. |
| `invokeAction(data, cb)` | Dispatches a JSON action document (`src/main/jni/core/action.go`, ~30 methods). |
| `quickSetup(initJson, setupJson, cb)` | One-shot mihomo init + profile apply; empty result string means success. |
| `startTUN(fd, cb, device, stack, address, dns, mtu): String?` | Starts the TUN listener and takes ownership of detached `fd`. Returns null once it runs, otherwise the reason (for example no config applied yet); `fd` is then closed. |
| `stopTun()` | Stops the TUN listener and closes its fd. Idempotent. |
| `setEventListener(cb)` | Registers a push-event sink (`null` to clear). |
| `getTraffic(): String` | Current bytes/sec snapshot (JSON). |
| `getTotalTraffic(): String` | Total bytes since process start (JSON). |
| `suspended(suspended: Boolean)` | Releases idle resources (`true`) or wakes the listener (`false`). |
| `forceGC()` | Hints the Go runtime to run GC. |
| `updateDNS(servers)` | Updates the system DNS fallback list (comma-separated IPs). |

### Actions

`invokeAction` takes `{"id": …, "method": …, "data": …}` and answers
`{"id": …, "method": …, "data": …, "code": 0 | -1}`. A few that keep replies
small:

| Method | `data` | Reply |
| :--- | :--- | :--- |
| `getConfigSummary` | profile path | Mode, `dns.enable`, the tun block's `enable` / `include-package` / `exclude-package`, proxy names and types, groups with their members, provider names, `rule-count`. Same keys as `getConfig`, without proxy settings. |
| `getConnections`, `subscribeConnections` | optional `{"limit": N, "offset": M}` (a JSON string or object), or a bare number as the limit | With `N > 0`, a page of up to `N` connections from `M` (both 0..2³¹−1), most recently started first with ties in ID order, plus `connectionsTotal` and `offset`; without it, every connection as before. Each call pages a fresh snapshot. |
| `setupConfig`, `updateConfig` | a JSON string of settings, now with an optional `"generation"` (int64, also in `quickSetup`'s `setupJson`) | `""` once applied, else why not. A front end numbers its configs with rising generations: generation `G > 0` is refused with `stale generation G ≤ M` while the core runs generation `M ≥ G`, or `stale generation G < F (fenced)` below a fence `F`. A refused config is not read and changes nothing. `0` or absent is unnumbered: applied as before, never refused, and the core then runs generation 0. |
| `fenceConfig` | `{"generation": G}`, a JSON string or object, `G ≥ 0` | `{"applied": N}`, the generation the core runs (0 for none or unnumbered). From then on every numbered config below `G` is refused; the answer waits for an apply that is running. To settle an apply whose answer was lost, fence at the generation you send next: the lost one runs if `applied` is its generation, and otherwise never will. |
| `validateFilter` | a proxy-group or provider `filter` / `exclude-filter` | `""` when the core compiles it, else why not. Split by a backtick and each part compiled with regexp2 as the core does; a config with a bad filter makes the core panic when it builds the group. |
| `updateGeoDatabases` | — | Updates the geo databases the accepted config reads, one at a time, each validated and swapped in with one rename. A list of `{"type", "file", "updated", "error"}`. |

A list reply (`getConnections`, `getDnsQueries`) or push event over 16 MiB
(the whole envelope) is replaced by `code: -1` and
`data: "too_large: <method> …"`; encoding stops as soon as it passes the
limit, and an id and method over 1 KiB get that error with an empty id. Page
large connection lists with `limit`/`offset` instead. Other replies, such as
`getConfig`, are sent whole at any size.

A core that lacks an action answers `code: -1` with
`data: "unknown method: <method>"`. Every `bridgeABI` 4 core has the actions
above except `validateFilter` (since v0.3.19), `fenceConfig` and
`generation` (after v0.3.19); an older core ignores `generation`.
`Clash.load` refuses a core of another ABI.

> [!NOTE]
> The version follows mihomo, not the API of the wrapper: pin an exact tag (`v1.19.36-flint.4`) and check `CHANGELOG.md` before upgrading. `bridgeABI()` increments on every breaking native boundary change.

## Building from Source

```sh
git clone https://github.com/oviron/libmihomo-android.git
cd libmihomo-android

export ANDROID_NDK=$HOME/Library/Android/sdk/ndk/28.0.13004108
./build-native.sh              # builds libclash.so for all 3 ABIs
./gradlew :assembleRelease     # builds libmihomo-jni.so + build/outputs/aar/libmihomo-android-release.aar
```

See [MAINTENANCE.md](MAINTENANCE.md) for the release pipeline, GPG key rotation, and upstream bump workflow.

## Flint Ecosystem

`libmihomo-android` powers [Flint for Android](https://github.com/oviron/flint-android) and is usable independently by any GPL-3.0 Android app. The `mihomo` and `utls` forks below are **temporary patchsets** maintained only while upstream catches up on specific features.

```mermaid
flowchart LR
  FD["<b>oviron/flint</b><br/>macOS · Windows · Linux"] --> MH
  FA["<b>oviron/flint-android</b><br/>Android app"] --> LM["<b>oviron/libmihomo-android</b><br/>Android JNI .aar"]
  LM --> MH["<b>oviron/mihomo</b><br/>temporary patchset"]
  MH --> UT["<b>oviron/utls</b><br/>temporary patchset"]
  MH -. "rebased onto" .-> UP["MetaCubeX/mihomo"]
```

| Repository | Role | Lifecycle |
| :--- | :--- | :--- |
| **[oviron/flint](https://github.com/oviron/flint)** | Native desktop client (macOS AppKit, Windows WPF, Linux GTK 4) | Standalone app |
| **[oviron/flint-android](https://github.com/oviron/flint-android)** | Android client (Flutter + Kotlin Material 3) | Standalone app |
| **[oviron/libmihomo-android](https://github.com/oviron/libmihomo-android)** | Standalone Android JNI `.aar` library wrapping mihomo | Standalone library |
| **[oviron/mihomo](https://github.com/oviron/mihomo)** | Patchset on `MetaCubeX/mihomo` | Temporary upstream bridge |
| **[oviron/utls](https://github.com/oviron/utls)** | Firefox 158, Chrome 155, P-256 key-share & zstd CVE fixes | Temporary upstream bridge |

## License & Security

Licensed under **GNU GPL-3.0** (see [LICENSE](LICENSE)). Upstream mihomo is GPL-3.0 and statically linked into `libclash.so`; per the FSF FAQ, Android apps shipping `libclash.so` are subject to GPL-3.0. If you need a permissive MIT-licensed DPI-bypass library for a proprietary Android app, see [oviron/libbyedpi-android](https://github.com/oviron/libbyedpi-android).

Report bugs in GitHub Issues; for security vulnerabilities see [SECURITY.md](SECURITY.md). Contributions require DCO sign-off (`git commit -s`) — see [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
