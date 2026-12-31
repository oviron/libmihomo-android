# Contributing to libmihomo-android

Thank you for considering a contribution to `libmihomo-android`! Please read [`README.md`](README.md), [`MAINTENANCE.md`](MAINTENANCE.md), and [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) before making substantial changes.

## Developer Certificate of Origin (DCO)

Every commit **must** include a `Signed-off-by` trailer certifying the [Developer Certificate of Origin](https://developercertificate.org/):

```sh
git commit -s -m "Describe the observable behavior change"
```

Pull requests without DCO sign-off on all commits cannot be merged.

## Development Setup

- **Go:** `1.27+` (see `.github/workflows/ci.yml`; `src/main/jni/core/go.mod` targets `go 1.26.0`)
- **Android NDK:** `28.0.13004108` (`ANDROID_NDK` env var)
- **JDK:** `17` (Temurin in CI)
- **Android SDK:** `compileSdk 36`, `minSdk 21`

```sh
# 1. Run Go vet and host-testable unit tests
cd src/main/jni/core
go vet ./...
go test -race ./dnsquery/ ./selection/ ./grouptest/ ./geodb/ ./reply/ ./connpage/ && go test ./configload/ ./inbounds/
cd ../../../..

# 2. Build libclash.so for all three ABIs (arm64-v8a, armeabi-v7a, x86_64)
export ANDROID_NDK=$HOME/Library/Android/sdk/ndk/28.0.13004108
./build-native.sh

# 3. Verify JNI exports and build the release .aar
./scripts/check-jni-exports.sh
./gradlew :assembleRelease
```

## Coding Conventions

- **English everywhere:** Source code, comments, tests, commit messages, PRs, and primary documentation use English.
- **Go formatting & linting:** Run `gofmt -w .` in `src/main/jni/core`; CI enforces `gofmt -d .` and `golangci-lint` (with `GOOS=android GOARCH=arm64 CGO_ENABLED=1`).
- **Kotlin linting:** Follow `detekt.yml`; CI runs `detekt` on `src/main/kotlin`.
- **JNI boundary discipline:** Keep the exported C/Go boundary minimal and verified by `scripts/check-jni-exports.sh` and `scripts/validate-jni-keep.sh`. Any breaking change to the native boundary must increment `bridgeABI` in `src/main/jni/core/lib.go` and `EXPECTED_BRIDGE_ABI` in `src/main/kotlin/io/github/oviron/libmihomo/Clash.kt`.
- **License:** This project is licensed under **GNU GPL-3.0** (`LICENSE`). Contributions are accepted under the same license.

## CI Pipeline

Every pull request runs `.github/workflows/ci.yml`:

1. `go-vuln` — runs `govulncheck` against `android/arm64` with release build tags (`with_gvisor,cmfa,no_tailscale,no_easytier,no_fake_tcp`)
2. `kotlin-lint` — runs `detekt` on `src/main/kotlin`
3. `secrets-scan` — runs `gitleaks` across full git history
4. `build` — checks `gofmt`, `golangci-lint`, `go test -race`, builds `libclash.so` for all ABIs, verifies JNI exports, and runs `./gradlew :assembleRelease`
5. `core-contract` — runs the [contract tests of Flint](https://github.com/flint-proxy/flint-android/blob/main/CONTRIBUTING.md#two-cores-one-contract) on an emulator with the library just built; a red one means the change breaks what the app relies on

## Pull Request Checklist

- [ ] Commits signed off with `git commit -s` (DCO)
- [ ] Host-testable Go packages pass (`cd src/main/jni/core && go vet ./... && go test -race ./dnsquery/ ./selection/ ./grouptest/ ./geodb/ ./reply/ ./connpage/ && go test ./configload/ ./inbounds/`)
- [ ] Android JNI bridge compiles and passes (`./build-native.sh`, `./scripts/check-jni-exports.sh`, and `./gradlew :assembleRelease` when Android SDK/NDK is available)
- [ ] `CHANGELOG.md` updated under `[Unreleased]` for user-visible changes
- [ ] `bridgeABI` and `EXPECTED_BRIDGE_ABI` bumped if the native boundary changed
