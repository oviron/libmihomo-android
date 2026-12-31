# Maintenance procedure

Bus-factor mitigation document. If the primary maintainer (oviron) goes silent
for 60+ days, fork this repo and continue using these instructions. Everything
needed is in the repo — no out-of-band secrets except the GPG private key and
hybrid signing seeds, which any successor can rotate.

## Build environment

- **Go**: CI and the release pipeline both pin 1.27 via `GO_VERSION` in
  `.github/workflows/{ci,release}.yml`, with `check-latest` so each run takes
  the newest 1.27 patch rather than the runner's cached one. Go supports only the two newest major
  releases, so bump this when 1.29 ships (≈ August 2027). `go.mod` declares
  `go 1.26.0` (the floor current `golang.org/x/*` requires). Its `godebug`
  block sets explicit settings instead of a `default=` level: hybrid
  post-quantum TLS key exchange on (`tlsmlkem`, `tlssecpmlkem`), SHA-1 TLS
  signatures off, RSA keys of at least 1024 bits, and SHA-256 subject key
  IDs. The rest follows the `go` line.
- **Build tags**: `with_gvisor,cmfa,no_tailscale,no_easytier,no_fake_tcp`, the
  default in `build-native.sh`; CI and the release both use it.
  `no_tailscale` and `no_easytier` drop mesh-VPN outbounds (~12 MB per ABI
  each). `no_fake_tcp` drops Hysteria's faketcp transport, which needs raw
  sockets and root; a proxy that uses it loads and fails on dial.
  Do not add `no_zerotier`: it removes an outbound that works in an app.
  `debug` (not in the default) adds the `crash` action and CPU profiling.
- **Android Gradle Plugin**, **Kotlin**: pinned in the `plugins` block of
  `build.gradle.kts`; Dependabot bumps them.
- **Gradle**: the version in `gradle/wrapper/gradle-wrapper.properties`
- **JDK**: 17+ (Temurin in CI)
- **Android NDK**: 28.0.13004108 (pinned in CI workflow)
- **Android SDK**: compileSdk 36, minSdk 21
- **OS**: ubuntu-latest in CI; locally Linux/macOS both fine

## Source layout

```
build-native.sh              # Driver — invokes `go build -buildmode=c-shared`
                             #   per ABI, drops libclash.so into src/main/jniLibs/<abi>/
build.gradle.kts             # AGP library project — packages the .aar from
                             #   the pre-built .so files plus the Kotlin facade
settings.gradle.kts
gradle.properties
gradle/, gradlew, gradlew.bat
src/main/AndroidManifest.xml # Empty library manifest
src/main/kotlin/             # Kotlin facade (Clash.kt)
src/main/jni/core/           # Go bridge sources — module
                             #   github.com/flint-proxy/libmihomo-android, depends
                             #   on metacubex/mihomo via go.mod
src/main/jniLibs/<abi>/      # Build artifacts — populated by build-native.sh,
                             #   gitignored
consumer-rules.pro           # R8/proguard rules shipped with the .aar
oviron-signing.pub.asc       # Maintainer GPG public key
```

The Go module path is `github.com/flint-proxy/libmihomo-android`; internal packages
live as subdirectories of `src/main/jni/core/`.

## How a release is made

Tags matching `v*` trigger the `release.yml` workflow:

1. Checks out the repo (no submodules — mihomo is pulled via `go.mod`).
2. Installs Go, JDK, NDK (with cache).
3. Runs `./build-native.sh` — produces `libclash.so` for all three ABIs.
4. Runs `./gradlew :assembleRelease` — packages the `.aar` (the Kotlin facade, `libclash.so` and `libmihomo-jni.so` for each ABI).
5. Renames the artifact to `libmihomo-android-<tag>.aar`, generates SHA-256.
6. GPG-signs the `.aar` (`.aar.asc`) and hybrid-signs it with Ed25519 +
   ML-DSA-65 (`.aar.sig` via `tools/sign-aar` and `oviron-signing-hybrid.pub`).
7. Runs Flint's contract of the cores on an emulator with that `.aar`
   (`core-contract.yaml` in flint-proxy/flint-android); a red one stops the release.
8. Creates a GitHub Release with five files attached (`.aar`, `.aar.sha256`,
   `.aar.asc`, `.aar.sig`, `.metadata.json`).

Cut a release manually:

```sh
# Make sure CI is green on main:
gh run list --limit 3

# Update CHANGELOG.md (mandatory):
$EDITOR CHANGELOG.md

# Tag and push:
git tag v<mihomo>-flint.<n>
git push origin v<mihomo>-flint.<n>

# Watch CI:
gh run watch
```

## How a new mihomo comes in

The core is [flint-proxy/mihomo](https://github.com/flint-proxy/mihomo), upstream mihomo
with our fixes. `go.mod` requires the upstream module and replaces it, and
`metacubex/utls` with it: a replace in a dependency does not reach this module.
When flint-proxy/mihomo cuts a new tag:

1. Update `go.mod` and rebuild:

   ```sh
   cd src/main/jni/core
   go mod edit -require=github.com/metacubex/mihomo@vUPSTREAM \
     -replace=github.com/metacubex/mihomo=github.com/flint-proxy/mihomo@vUPSTREAM-flint.N
   # the uTLS of that tag: go mod edit -json there, "Replace"
   go mod tidy
   cd ../../../..
   ANDROID_NDK=$HOME/Library/Android/sdk/ndk/28.0.13004108 ./build-native.sh
   ```

   The library is tagged like the core it embeds, `v<mihomo>-flint.<n>`, with a
   number of its own: a change of the library alone raises it as well.

2. If `go build` fails — mihomo broke our bridge. Read the compile error,
   patch the file it names in `src/main/jni/core/` (most cases are renamed mihomo internals
   under `dialer`, `tunnel`, `listener/sing_tun`). Bump `bridgeABI` in
   `lib.go` and `EXPECTED_BRIDGE_ABI` in `Clash.kt` if the JNI surface
   itself changed (a signature counts, not only a new or removed export).
   An app then refuses a core of another ABI at `Clash.load`, so release
   notes say which app version needs the core.

3. Smoke-test the produced `.so`:

   ```sh
   nm -D src/main/jniLibs/arm64-v8a/libclash.so | grep -E ' T (invokeAction|startTUN|quickSetup|stopTun|setEventListener|getTraffic|getTotalTraffic|suspend|forceGC|updateDns|bridgeABI)$' | wc -l
   # Expected: 11
   ```

4. Commit, update `CHANGELOG.md`, tag, push.

Upstream cuts ≈1.5 tags per month; ~80% are additive (no work), ~15% need only a
`go.mod` bump, ~5% break the bridge and require a one-or-two line patch.

## Profile-guided optimization

`go build` uses `src/main/jni/core/default.pgo` when it exists (`-pgo=auto`),
for every ABI. No profile is committed yet. To make one:

1. Build a debug core and package it into the app as usual:

   ```sh
   GO_TAGS=with_gvisor,cmfa,no_tailscale,no_easytier,no_fake_tcp,debug \
     ANDROID_NDK=$HOME/Library/Android/sdk/ndk/28.0.13004108 ./build-native.sh
   ```

2. With the VPN on, send the action `startCpuProfile` with a path in the
   app's files directory as `data` (for example
   `/data/data/<package>/files/cpu.pprof`).
3. Use the device normally for 10–30 minutes: browsing, video, a speed test.
4. Send `stopCpuProfile`, which answers with the path, and pull the file:

   ```sh
   adb exec-out run-as <package> cat files/cpu.pprof > src/main/jni/core/default.pgo
   ```

5. Rebuild the release core, compare `.so` size and CPU time against the
   previous build, and commit `default.pgo` with the numbers in the PR.
   Refresh it after a large upstream bump.

Release builds answer both actions with an error.

## GPG signing key

The maintainer's GPG key is RSA 4096 `4A94DA488A4C5033`, fingerprint
`1139C91B6525883E6783DCF04A94DA488A4C5033`. Public key committed at repo root
as `oviron-signing.pub.asc` (same key as
[oviron/libbyedpi-android](https://github.com/oviron/libbyedpi-android) — one
trust anchor for both libraries).

CI uses the key via GitHub Actions secrets `GPG_PRIVATE_KEY` (armored secret
key) and `GPG_PASSPHRASE`. To rotate:

1. Generate new GPG key: `gpg --full-generate-key`.
2. `gh secret set GPG_PRIVATE_KEY --repo flint-proxy/libmihomo-android < secret.asc`
3. `gh secret set GPG_PASSPHRASE --repo flint-proxy/libmihomo-android`
4. Replace `oviron-signing.pub.asc` with the new public key.
5. Announce in the next release notes, ideally with a cross-signature from the
   old key.

After cutting any release, push the public key to a keyserver so consumers can
fetch it independently of the repo:

```sh
gpg --keyserver keys.openpgp.org --send-keys 4A94DA488A4C5033
```

## Hybrid signing keys (Ed25519 + ML-DSA-65)

Release `.aar` artifacts are also signed with a hybrid Ed25519 + ML-DSA-65
(FIPS 204) keypair via `tools/sign-aar`. The public keys live in
`oviron-signing-hybrid.pub`, and the 32-byte base64 seeds live in GitHub Actions
secrets `AAR_ED25519_KEY` and `AAR_MLDSA65_KEY`.

To rotate or provision for a fork before cutting a release tag:

1. Generate a fresh keypair into a temporary directory:
   ```sh
   (cd tools/sign-aar && go run . -gen-dir /tmp/aar-keys)
   ```
2. Upload the seeds to GitHub Actions secrets without printing them:
   ```sh
   gh secret set AAR_ED25519_KEY --repo <owner>/libmihomo-android < /tmp/aar-keys/ed25519.seed
   gh secret set AAR_MLDSA65_KEY --repo <owner>/libmihomo-android < /tmp/aar-keys/mldsa65.seed
   ```
3. Copy `/tmp/aar-keys/oviron-signing-hybrid.pub` to the repository root,
   remove `/tmp/aar-keys`, and commit `oviron-signing-hybrid.pub`.

### Signing libconcord-android

`flint-proxy/libconcord-android` has no keys: `sign-concord.yml` here signs its `.aar` after
checking the attestation from that repository. For a published release:

```sh
gh workflow run sign-concord.yml -R flint-proxy/libmihomo-android -f tag=vX.Y.Z-flint.N
gh run download <run id> -R flint-proxy/libmihomo-android -n signatures -D signatures
gh release upload vX.Y.Z-flint.N signatures/* -R flint-proxy/libconcord-android
```

## Verifying releases at build time

Recommended consumer-side pattern (`build.gradle.kts`):

```kotlin
val mihomoVersion = "1.19.36-flint.4"
val mihomoSha = "<paste from libmihomo-android-vX.Y.Z.aar.sha256>"
val mihomoAar = layout.buildDirectory.file("libs/libmihomo-android-v$mihomoVersion.aar")

val downloadMihomo = tasks.register("downloadMihomo") {
    outputs.file(mihomoAar)
    doLast {
        val target = mihomoAar.get().asFile
        target.parentFile.mkdirs()
        val url = "https://github.com/flint-proxy/libmihomo-android/releases/download/v$mihomoVersion/libmihomo-android-v$mihomoVersion.aar"
        target.outputStream().use { out ->
            uri(url).toURL().openStream().use { it.copyTo(out) }
        }
        val actual = java.security.MessageDigest.getInstance("SHA-256")
            .digest(target.readBytes())
            .joinToString("") { "%02x".format(it) }
        require(actual.equals(mihomoSha, ignoreCase = true)) {
            "libmihomo SHA-256 mismatch: expected=$mihomoSha actual=$actual"
        }
    }
}
```

## Reproducibility

A given source tree + the same pinned AGP/Kotlin/Go/NDK toolchain produces
byte-identical artifacts. Go is compiled with `-trimpath` and
  `-ldflags="-w -s -buildid="` (no source paths, debug info or build ID). AGP applies zip epoch normalization
to the `.aar`.

Stronger reproducibility (across NDK patch revisions or different host
platforms) is not claimed.

## Mirror

GitHub Releases is currently the only distribution channel. Mirroring to a
non-GitHub host (Codeberg / IPFS / etc.) is **deferred until concrete need**.
If GitHub deletes this repo: consumers downloading via fixed URL lose access;
the build is reproducible from any local clone per the section above. Any
third party can fork to alternative hosting and continue releases.

## Contact

- Primary maintainer: oviron (@oviron on GitHub)
- Security disclosures: see `SECURITY.md`
- Issues / questions: GitHub Issues
