# Changelog

All notable changes to this project will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
The version is the one of the bundled mihomo and the number of our build on it,
`v<mihomo>-flint.<n>`; it says nothing about the API, whose breaking changes
bump `bridgeABI`. Up to 0.3.23 the library had versions of its own.

## [Unreleased]

## [1.19.36-flint.5] — 2026-12-31

The core is `flint-proxy/mihomo v1.19.36-flint.5`, tested against Xray-core
26.12.31. The API and `bridgeABI` (4) are unchanged.

### Fixed

- A node with `reality-opts` and no `client-version` reports Xray 26.12.31 to
  the server. It reported 1.8.2, and a server with `minClientVer` answered with
  its cover site. A server with a `maxClientVer` below 26.12.31 now needs
  `client-version` in the profile.

## [1.19.36-flint.4] — 2026-12-31

The core is `oviron/mihomo v1.19.36-flint.4`, tested against Xray-core
26.12.31. The API and `bridgeABI` (4) are unchanged.

### Fixed

- XHTTP with the `client-fingerprint` of Firefox or Safari: the default
  `User-Agent` and the headers next to it are of that browser. They were of
  Chrome and did not match the ClientHello.

## [1.19.36-flint.3] — 2026-12-31

The core is `oviron/mihomo v1.19.36-flint.3`. The API and `bridgeABI` (4) are
unchanged.

### Fixed

- VLESS `encryption` with 0-RTT: a ticket the server rejected stays expired
  when the clock of the device is set back.
- HTTPUpgrade: `ed` in the path takes precedence over `max-early-data`.
- The selected node of `select` and `url-test` groups is read and written
  without a data race.
- A group leaves a dead node also when the node failed while a health check
  was already running, and no longer holds on to nodes its provider replaced.

## [1.19.36-flint.2] — 2026-12-31

The core is still `oviron/mihomo v1.19.36-flint.1`; this is a fix of the
wrapper. The API and `bridgeABI` (4) are unchanged.

### Fixed

- A stopped core holds no proxy port. `stopListener` and `stopTun` closed only
  the TUN, so the HTTP and SOCKS ports went on serving, and a config set up
  while the core was stopped opened them. They now open with `startListener`,
  `startTUN` or `quickSetup`, and close with the stop. `dns.listen` stays open
  as long as a config is in force, as before.
- A stop during a `quickSetup` whose config is then refused no longer leaves
  the core marked as running.
- An action that is no JSON is answered with the usual reply (`code` -1 and the
  reason) instead of bare text, and its callback is released.

## [1.19.36-flint.1] — 2026-12-30

One library in place of three lines: the core is
[oviron/mihomo](https://github.com/oviron/mihomo) `v1.19.36-flint.1`, mihomo
`v1.19.36` with the fixes that came in the prereleases `v0.3.x-compat.N`. The
API and `bridgeABI` (4) are those of 0.3.23.

New since `v0.3.23-compat.3`:

- A proxy group with a health check leaves a dead node also when there is
  little traffic. Its dials time out one by one and never gathered into the
  failures that start a check, so the group stayed on the node for up to
  `interval`.
- `url-test` no longer picks a dead first node while no alive one has a
  measured delay (MetaCubeX/mihomo#3703).

Compared with 0.3.23, which embedded upstream mihomo:

### Added
- `client-fingerprint: chrome155` sends the ClientHello of Chrome 155 on macOS
  with an X25519MLKEM768 key share, as captured by refraction-networking/utls;
  the default fingerprint of Xray-core v26.12.22. `chrome` stays Chrome 133.
- `testseed` for VLESS with `flow: xtls-rprx-vision` pads the way Xray-core
  does: without it blocks of 900 bytes and more, such as a post-quantum inner
  ClientHello, go out unpadded. The fix is off until the key is set, for
  example `testseed: [900, 500, 900, 256]`.
- `reality-opts.client-version` and `grpc-opts.authority`.

### Changed
- `client-fingerprint: firefox` sends the ClientHello of current Firefox stable
  (Firefox 158) in normal browsing mode; upstream sends Firefox 148. Both
  carry an X25519MLKEM768 key share. Over REALITY, mihomo sends the
  post-quantum key share only with `reality-opts.support-x25519mlkem768:
  true`.
- XHTTP reads the defaults of its padding obfuscation keys and a `?query` in
  the path the way Xray-core does; `?ed=N` in an HTTPUpgrade path turns on
  fast open.

### Fixed
- Fingerprints that offer X25519 and P-256 key shares, such as `firefox` and
  `firefox120`, finish the handshake when the server picks P-256 instead of
  failing (refraction-networking/utls#433).
- VLESS `encryption` with 0-RTT works after the phone slept: the client keeps
  the expiry of its ticket on the wall clock, as the server does. The monotonic
  clock stands still during sleep, and the client went on with a ticket the
  server had dropped.
- With a Chrome `client-fingerprint`, WebSocket and HTTPUpgrade over TLS no
  longer send ALPS, which Chrome sends only next to `h2`, and any fingerprint
  sends full-size TLS records from the start, as browsers do.
- XHTTP names a current Chrome, Edge or Firefox in its `User-Agent`; the
  browsers release every two weeks since September 2026.
- The SOCKS5 outbound fails a request the server rejected instead of going on
  with a garbage address. VLESS `encryption` bounds a record by 16640 bytes
  like Xray-core, not by 17000.
- VLESS with `flow: xtls-rprx-vision` and no `testseed` no longer switches to
  direct copy in the middle of an inner TLS record (MetaCubeX/mihomo#3578), and
  its padding is zeroed: it could carry old data of the buffer pool to the
  server.
- VLESS with `flow: xtls-rprx-vision` no longer breaks one connection in 256
  when the server switches to direct copy inside an inner TLS record, as
  Xray-core before 26.12.22 does: a first raw byte of `0x15` was taken for a
  TLS alert (MetaCubeX/mihomo#3696). It still is in the rare case that the last
  outer record before the switch carries a single byte.
- Bug fixes from open upstream pull requests. uTLS: the TLS 1.3 Certificate
  message is hashed as received (`invalid signature by the server
  certificate` on some servers), an ECH rejection is verified against the
  public name, and the key share private keys (about 8 KiB per connection
  with ML-KEM) are dropped after the handshake. mihomo: a closed gRPC conn
  cancels its stream, `url-test` fails over again after a provider refresh,
  a reload with `store-fake-ip` keeps the fake-ip cache file, a reload
  closes the old WireGuard/AmneziaWG device, the HTTP inbound no longer reads
  a rejected request's body as the next request, a `dialer-proxy` cycle
  fails instead of recursing, a proxy group no longer holds its failure lock
  through a health check, the SOCKS5 inbound with `authentication` relays UDP
  only for a client that has associated and `IN-USER` rules match that UDP,
  UDP from one socket to several tunnel listeners is kept apart, a broken
  download of `geosite.dat` or `geoip.dat` does not replace a working file, a
  MASQUE (WARP) tunnel that reconnects no longer loses its first packet, an
  invalid `filter` or `exclude-filter` of a group is a config error instead of
  a panic, and the health check no longer races with the update of its
  provider.

### Removed
- The line `v0.3.x-full.N` with the client side of Finalmask, Mux.Cool, MASQUE
  over Xray, XDRIVE and reverse. `v0.3.23-full.3` is its last release.

## [0.3.23] — 2026-12-24

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.35` → `v1.19.36`. No CVE fixes this time. New: a `naive` outbound
  (NaiveProxy) with UDP over TCP, Sudoku v2, and the
  `ssh-mldsa44-ed25519` algorithm for the SSH outbound. The client-path
  fixes: number ranges out of bounds in a config are rejected instead of
  overflowing, a VLESS UDP packet larger than the read buffer is truncated
  instead of failing the read, h2mux no longer sends uninitialized padding,
  Mekya no longer spins when `polling-interval-initial` is omitted, and
  `ss://` links with padded base64 and the `host` of Trojan WebSocket links
  are read correctly. The `naive` outbound makes `libclash.so` about 5 MB
  larger per ABI. Bridge untouched: `bridgeABI` stays 4.

## [0.3.22] — 2026-12-12

### Changed
- Bumped Go dependencies of the core: `github.com/gofrs/uuid/v5` `v5.4.0` →
  `v5.5.1`, `github.com/miekg/dns` `v1.1.73` → `v1.1.74`,
  `github.com/oschwald/maxminddb-golang` `v1.12.0` → `v1.13.1`,
  `golang.org/x/sys` `v0.50.0` → `v0.51.0`. No CVE fixes. Bridge untouched:
  `bridgeABI` stays 4.

## [0.3.21] — 2026-12-12

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.34` → `v1.19.35`. No CVE fixes this time. `random` no longer picks
  the `ios` fingerprint, so every fingerprint it picks carries an
  X25519MLKEM768 key share. The client-path fixes: PROCESS-NAME and
  PROCESS-PATH rules no longer miss when a process exits during the lookup,
  domains are lowercased before rule matching, in-flight DNS lookups are
  dropped on a connection reset, a DIRECT UDP self-loop on a source port
  collision is avoided, expired XHTTP connections are no longer reused, the
  `msftncsi` typo in the default `fake-ip-filter` is fixed, ShadowTLS v2
  works with X25519MLKEM768, and several IPv6 fixes in TUN. New options:
  `max-receive-buffer-per-stream` for XHTTP over HTTP/2 and turning off the
  redir-host mapping in fake-ip mode. The wasm compiler engine is enabled on
  Android.

## [0.3.20] — 2026-12-11

### Added
- Config generations. `setupConfig`, `updateConfig` and `quickSetup` take an
  optional `"generation"` (int64); the core refuses a numbered config no newer
  than the one it runs with `stale generation N ≤ M`, without reading it or
  changing anything, so a late apply can no longer replace a newer one.
  Absent or 0 applies as before.
- `fenceConfig` action: `{"generation": G}` refuses every numbered config
  below `G` from then on and answers `{"applied": N}`, the generation the
  core runs. A front end settles an apply whose answer it lost without a
  full apply: it fences at the generation it sends next, and the lost one
  either runs now or never will.

### Fixed
- A `quickSetup` that fails while the listeners run no longer marks them
  stopped; the running config keeps running, as it did before the call.

### Security
- `golang.org/x/net` v0.64.0 (GO-2026-7051: excessive CPU use in IDNA processing, reachable from the geo database download).

## [0.3.19] — 2026-12-11

### Added
- `validateFilter` action: whether a proxy-group or provider `filter` or
  `exclude-filter` compiles the way the core compiles it (split by a
  backtick, each part a regexp2 pattern). A front end can refuse a bad filter
  before it reaches the core, which panics on one when it builds the group.

## [0.3.18] — 2026-12-10

### Changed
- `testGroups` sends each member's delay as a `groupDelay` message as soon as
  that member's test ends, so one dead node no longer holds every other
  result back until its timeout. Each group is still sent whole once its
  members are done and an unpinned url-test group is seated; that message and
  the reply carry the final values.

## [0.3.17] — 2026-12-09

**`bridgeABI` 4.** `startTUN` now returns its error, so the JNI signature
changed. The facade checks the JNI layer (`libmihomo-jni.so`, new
`nativeJniABI`) and `libclash.so` (`bridgeABI`) separately against
`EXPECTED_BRIDGE_ABI`. An app built for ABI 3 refuses this core at
`Clash.load`, and this facade refuses an ABI-3 core or JNI layer. Update the
app and the core together.

### Security
- A config that fails no longer replaces the running one. Before, any parse
  error (including a rule whose geo database is missing and cannot be
  downloaded) applied mihomo's default config, which has no rules, and a live
  tunnel sent everything DIRECT. `setupConfig` and `quickSetup` now return the
  error and leave the running config, its listeners, the proxy-group order and
  the geo databases kept up to date as they were; on a cold start nothing is
  applied.
- A candidate's tunnel mode no longer reaches the running tunnel while the
  candidate parses. mihomo applies a candidate's general settings for the
  whole parse, which can last minutes while a geo database downloads, and a
  candidate with `mode: direct` routed the live tunnel DIRECT meanwhile. The
  settings parsing only copies are now parsed with the live values: mode,
  interface, routing mark, keep-alive, TCP concurrency, process lookup,
  unified delay, TFO and MPTCP.
- A candidate that switches `geodata-mode` and looks countries up gets the
  country database of its mode downloaded (from its own `geox-url`, with its
  own `global-ua`) and validated before the parse, or is refused. Without this, mihomo switches the live tunnel to the new mode
  for the whole parse and downloads the database only later in it. A live
  GEOIP match in MMDB mode before that ends the process. Which rules use geo
  databases is read with mihomo's own rule parsers, so text inside another
  rule's payload is not mistaken for one.
- `startTUN` refuses to start while no config is applied, or without a file
  descriptor (a core without a TUN is the `startListener` action). It
  returns why it did not start: the facade's `startTUN` returns `String?`,
  null once the TUN runs. On any failure the passed `fd` is closed; an
  invalid address used to leave it open.
- `getCountryCode` and geo updates no longer end the process through
  mihomo's `log.Fatalln` when `GEOIP.metadb` or `ASN.mmdb` is missing or
  damaged. `getCountryCode` reads the MMDB through its own reader:
  - it opens a file only once every record decodes, so a partial file is
    never used;
  - the reader and its record type are published together and never closed
    under a lookup;
  - a missing, partial, foreign or malformed database is an error
    (`code` -1), tried again on the next lookup.

### Added
- `updateGeoDatabases` action: updates only the geo databases the applied
  config reads, through the same serialized, validated, atomic path as the
  scheduled update, and answers one `{type, file, updated, error}` per file.
- `getConfigSummary` action: mode, DNS and tun switches, proxy names and
  types, groups with their members, provider names and the rule count, with
  the keys of `getConfig` but without proxy settings. `getConfig` is kept.
- Optional paging `{"limit": N, "offset": M}` for `getConnections` and
  `subscribeConnections`, as a JSON string or object, or a bare number as the
  limit. Both must be integers in 0..2³¹−1. A page holds the most recently
  started connections, ties in ID order, plus `connectionsTotal` and
  `offset`; each call pages a fresh snapshot. Without paging the full
  snapshot is sent as before.
- Optional `memory-limit-mb` in the init params sets the Go runtime's soft
  memory limit (`debug.SetMemoryLimit`); 0 or absent leaves it unchanged, a
  value outside 1..65536 is ignored with a warning.
- `startCpuProfile` / `stopCpuProfile` actions in `debug` builds for
  collecting a PGO profile (see `MAINTENANCE.md`); release builds answer
  them with an error.

### Changed
- List replies a consumer can page or do without (`getConnections`,
  `getDnsQueries`, and push events such as the connections stream) are
  refused over 16 MiB (the whole envelope) with `code: -1` and
  `too_large: <method> …`.
  - A string payload is measured before it is escaped. Any other value is
    streamed through `encoding/json/v2` (with v1 output) and encoding stops
    at the limit, so an oversized reply is never built whole. A toolchain
    without that package (before Go 1.27, or `GOEXPERIMENT=nojsonv2`) uses
    v1, then checks.
  - An id and method over 1 KiB are refused with an empty id, so the
    refusal itself stays under the cap.

  Every other reply (`getConfig`, `getProxies`, …) is sent whole at any size,
  as before. Every reply over 1 MiB is logged with its method and size. A
  reply that cannot be encoded now answers with an error instead of never
  calling back. The envelope is built once around the encoded data instead
  of being marshaled a second time.
- The default build tags add `no_fake_tcp`: Hysteria's faketcp transport
  needs root and cannot work in an app. A faketcp Hysteria proxy still loads
  and its dial fails with mihomo's "faketcp is not supported on this
  platform", as it did without root.
- Corrected `MAINTENANCE.md` (the `godebug` settings, where the AGP, Kotlin
  and Gradle versions are pinned) and the `quickSetup` example in the README.
- Geo database updates (`updateGeoData` and the scheduled `geo-auto-update`)
  go through the new `geodb` package. One lock covers our writers and the
  config parse, where mihomo may download a database itself.
  - A replacement must be an MMDB in which every record decodes in the layout
    mihomo reads for its type (`sing-geoip`, `Meta-geoip0`, MaxMind's for
    any other name). The check walks all networks: on a laptop, 0.12–0.14 s
    for the shipped 9.6 MB `GEOIP.metadb` and 0.23–0.26 s for the 10.8 MB
    `ASN.mmdb`.
  - A `.dat` must hold `cn`, which mihomo's own check loads, and every list
    the config names.
  - The file is swapped in with one rename.
  - A damaged file on disk is fetched in full, without `If-None-Match`, so a
    `304` cannot keep it.
  - ASN databases of the `ipinfo` type are refused: mihomo's `LookupASN`
    panics on any address they lack.
  - The scheduled update covers the databases the accepted config reads, not
    mihomo's sticky `geodata.*Enable` flags, which a refused config also sets.
  - `updateGeoData` with an unknown `geo-type` is now an error.
- `scripts/validate-jni-keep.sh` also pairs every Kotlin `external fun` with
  its JNI function.

Group selections are still set after mihomo applies the config and
initializes its providers, as in 0.3.16. A profile with nothing in it is
applied as upstream does.

### Known limitations (upstream mihomo)
- Providers are initialized as upstream does, after the config is published
  (`hub/executor/executor.go`, `loadProvider`). A provider that fails to
  load is only logged: a RULE-SET without content matches nothing, and a
  group of an empty provider routes DIRECT. This is unchanged from 0.3.16.
- `component/mmdb/mmdb.go`: GEOIP and IP-ASN rules read a global reader
  behind a `sync.Once` that `ReloadIP`/`ReloadASN` reset after an update. A
  rule copying the reader at that moment can see it half written. The update
  loads the new file at once and never unmaps the old one, where mihomo's own
  updater closes it first.
- `constant/path.go` `MMDB()`/`ASN()` write a package global on every call;
  this package serializes its own calls only.
- mihomo writes geo files outside our lock when a provider loads or refreshes
  and its classical rules need a database (`geodata.Init*`). `getCountryCode`
  does not use such a file until it is complete.
- During a parse, the candidate's geodata mode, loader, site matcher, geo
  URLs, user agent, ETag switch and `ipv6` apply to the running tunnel, as
  upstream (`temporaryUpdateGeneral`). For a candidate with country lookups
  the candidate-mode database is ensured first. A candidate without them
  that switches from `.dat` to MMDB mode is parsed as in 0.3.16: a live GEOIP
  match during that parse can still open a missing MMDB. A live GEOIP code
  missing from the candidate-mode database does not match, and DNS may answer
  AAAA while a candidate that turns `ipv6` on is parsed.
- If the MMDB file is deleted by something else while GEOIP rules run and a
  profile without GEOIP rules is parsed, a rule lookup reaches
  `mmdb.IPInstance`, which ends the process (`component/mmdb/mmdb.go`). No
  flow of the app deletes it.
- `go test -race ./configload/` reports races inside mihomo
  (`log.SetLevel`, `DefaultRawConfig` against `ApplyConfig`); CI runs it
  without `-race`.

Bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo) (`v1.19.34`)
unchanged; `bridgeABI` `4`.

## [0.3.16] — 2026-12-07

### Security
- Added hybrid **Ed25519 + ML-DSA-65** (FIPS 204) detached release signatures
  (`libmihomo-android-vX.Y.Z.aar.sig`) generated with Go 1.27 stdlib
  `crypto/ed25519` and `crypto/mldsa` via `tools/sign-aar`, with public keys
  committed in `oviron-signing-hybrid.pub`
  ([#48](https://github.com/oviron/libmihomo-android/issues/48)).
- Kept OpenPGP RSA-4096 `.aar.asc` detached signatures alongside `.aar.sig` for
  transition compatibility.

### Changed
- Updated `.github/workflows/release.yml` to sign and verify `.aar.sig` and
  publish all 5 release assets (`.aar`, `.aar.sha256`, `.aar.asc`, `.aar.sig`,
  `.metadata.json`), and added `tools/sign-aar` checks to CI.
- Documented hybrid signature verification in `README.md` and `SECURITY.md`.

Bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo) (`v1.19.34`),
JNI/facade surface, and `bridgeABI` (`3`) unchanged.

## [0.3.15] — 2026-12-07

### Security
- Replaced `godebug default=go1.20` in `src/main/jni/core/go.mod` with explicit
  modern crypto defaults (`tlsmlkem=1`, `tlssecpmlkem=1`, `tlssha1=0`,
  `rsa1024min=1`, `x509sha256skid=1`), enabling Go stdlib `crypto/tls` hybrid
  post-quantum TLS key exchange (`X25519MLKEM768`, `SecP256r1MLKEM768`,
  `SecP384r1MLKEM1024`) and Go 1.26 `crypto/x509` defaults (including rejecting
  certificates with negative serial numbers) while preserving classical
  key-exchange fallback for existing servers
  ([#46](https://github.com/oviron/libmihomo-android/issues/46)).
- Exported the hardened OpenPGP signing key `4A94DA488A4C5033` to
  `oviron-signing.pub.asc` (SHA-512/SHA-384/SHA-256 and AES-256 preferences,
  key expiration set) and updated `SECURITY.md` to make GitHub Private Security
  Advisories the primary reporting channel
  ([#47](https://github.com/oviron/libmihomo-android/issues/47)).
- Bumped `github.com/gobwas/ws` to `v1.5.0` (GO-2026-6940).
- Pinned all GitHub Actions in `.github/workflows/ci.yml` (including
  `gitleaks/gitleaks-action`) to full 40-character commit SHAs.

### Added
- `CONTRIBUTING.md` (requiring DCO `git commit -s`) and `CODE_OF_CONDUCT.md`
  (Contributor Covenant).

Bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo) (`v1.19.34`),
JNI/facade surface, and `bridgeABI` (`3`) unchanged; all three ABIs rebuild clean
and export the expected 11 symbols.

## [0.3.14] — 2026-11-15

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.33` → `v1.19.34` (17 upstream commits). uTLS moves from
  `metacubex/utls` `v1.8.8` to `v1.9.0-alpha.1`: `client-fingerprint: firefox`
  now sends the Firefox 148 ClientHello with an X25519MLKEM768 key share
  instead of Firefox 120 without one, and `safari` moves from Safari 16 to
  Safari 26.3. `chrome` (Chrome 133) and `firefox120` are unchanged. Over
  REALITY the post-quantum key share is still sent only with
  `reality-opts.support-x25519mlkem768: true`. The client-path fixes: TCP Fast
  Open works again on Go 1.26.9+ / 1.27.2+ (this library builds with 1.27),
  data an HTTP proxy sends along with its CONNECT response is no longer
  dropped, cached data is drained before reading upstream, SSH outbounds close
  when the underlying write fails, and a SOCKS domain length can no longer
  overflow. Additive: Snell v6. Dependencies that come along: `sing` `0.5.8` →
  `0.5.9`, `sing-tun` `0.4.28` → `0.4.29`, `mieru` `3.38.1` → `3.39.0`,
  `tfo-go`.
- Bumped `github.com/andybalholm/brotli` `v1.1.1` → `v1.2.8` and
  `github.com/klauspost/compress` `v1.17.9` → `v1.20.4` ahead of mihomo, for
  GO-2026-6888 (unbounded allocation on a crafted brotli stream) and
  GO-2026-6865 (panic on two-block frames), both reachable from the bridge.
- CI and the release take the newest Go 1.27 patch (`check-latest`) instead of
  the runner's cached one; the previous release was built with 1.27.3, which
  lacks the GO-2026-6859 `net/http` fix.

JNI/facade surface and `bridgeABI` (`3`) unchanged; all three ABIs rebuild
clean and export the expected 11 symbols.

## [0.3.13] — 2026-11-02

### Fixed
- A `libclash.so` loaded from a directory other than the app's native library
  dir never served a call. It had no `DT_SONAME`, so on Android (target SDK 23+)
  the `DT_NEEDED libclash.so` of `libmihomo-jni.so` did not match it, and the
  linker mapped the APK copy as a second Go runtime and bound the JNI shim to
  that. `libclash.so` now carries `DT_SONAME libclash.so`, and
  `Clash.load(dir)` runs the core from `dir`. Same mihomo `v1.19.33`, JNI/facade
  surface and `bridgeABI` (`3`).

## [0.3.12] — 2026-10-26

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.32` → `v1.19.33` (11 upstream commits). Security: CVE-2026-97031 in
  crypto/tls, fixed through `metacubex/tls` `0.1.8` → `0.1.9`. The client-path
  fixes: a URL test that answers in under a millisecond is no longer reported
  as a failure, DoH dials the query already gave up on no longer pile up, the
  fake-ip pool keeps its allocation state across a reload, and the
  dialer-proxy cycle check no longer takes quadratic time and memory.
  WireGuard now sets up its device and stack lazily. Additive: a `dns-mode`
  option for tun. Dependencies that come along: `sing-tun` `0.4.27` →
  `0.4.28`, `mieru` `3.38.0` → `3.38.1`, plus `mipstack` and
  `sing-wireguard`. A source-mode `govulncheck` of the android/arm64 build
  reports nothing reachable. JNI/facade surface and `bridgeABI` (`3`)
  unchanged; all three ABIs rebuild clean and export the expected 11 symbols.

## [0.3.11] — 2026-10-14

### Fixed
- Each mihomo log line reached logcat twice (and the log file, at info level), once under
  `libclash` and again under `libclash-stderr`: mihomo also prints it to stdout
  through logrus. That copy is now discarded.

### Changed
- `startTUN` takes ownership of the fd and `stopTun` closes it: pass
  `ParcelFileDescriptor.detachFd()`. A consumer that kept the descriptor got a
  silent fdsan abort on `stopTun` ([#17](https://github.com/oviron/libmihomo-android/issues/17)).
- Bumped `google.golang.org/protobuf` to `v1.36.12` (and `github.com/google/go-cmp`
  to `v0.7.0` with it). Under Go 1.26+ the old protobuf kept every exported method
  in the binary (golang/protobuf#1704); `libclash.so` shrinks by ~7 MB per ABI,
  arm64 50.4 → 43.5 MB.

## [0.3.10] — 2026-10-14

### Changed
- Bumped `golang.org/x/sys` to `0.49.0` and `golang.org/x/sync` to `0.24.0`.
  The bundled mihomo stays on `v1.19.32`, the latest release.

## [0.3.9] — 2026-10-14

### Added
- `testGroups` action: tests the named groups and every group nested in them
  at once, each under its own test URL; a parent tests a nested group only
  after that group re-picked. An unpinned `url-test` group is then seated on its
  fastest member: a test the user asked for skips the tolerance, which still
  keeps background health checks from flapping. A pin stays, unlike mihomo's
  REST `/group/{name}/delay`, which clears it, and so does a pin set while the
  test runs. A reply outside the group's `expected-status` counts as a failure.
  Each group reports as it finishes through a `groupDelay` event; the action
  returns all delays, with a nested group's leaf given the delay its parent
  picked by.

### Fixed
- `geo-auto-update` now runs. mihomo starts its schedule only from its CLI
  `main`, so a config asking for it never refreshed the Geo databases here. The
  loop checks hourly and follows a later config's interval or switch-off.

### Changed
- A delay test waits up to 30 s for one of the 256 test slots instead of
  failing at once, so a group test over a big subscription does not report
  false timeouts.

## [0.3.8] — 2026-10-13

### Fixed
- Unpinning a node in a `url-test` or `fallback` group. The host app clears a
  pin by selecting the empty name, which went to mihomo's `Set()`; that
  resolves a name among the members and refuses `""` with `proxy not exist`,
  so the group stayed on the pinned node until the core restarted. An empty
  name now goes through `ForceSet("")`, the same split mihomo uses in its own
  REST handlers. A `Selector` group is unaffected: it never pins.

### Security
- `golang.org/x/net` v0.59.0 -> v0.60.0, which carries the HTTP/2 fixes from
  GO-2026-6610, -6611, -6612 and -6617. Built against Go 1.27.2 or newer, the
  core now scans clean.

## [0.3.7] — 2026-10-04

### Added
- DNS query history. The core keeps the last 500 queries that reach mihomo's
  `resolver.DefaultService`: TUN DNS hijack and the `dns` outbound. Each entry
  has domain, query type, answers, rcode or error, latency in ms, and time.
  The service is wrapped after every config apply, so no mihomo fork is
  needed. Two new actions for `invokeAction`: `getDnsQueries` returns a JSON
  array, newest first; `clearDnsQueries` empties it. Not recorded: the
  `dns.listen` server (it keeps its own service reference) and lookups the core
  makes for itself (proxy server names, rule matching). JNI surface and
  `bridgeABI` (`3`) unchanged.

### Changed
- Build toolchain: Kotlin `2.2.10` → `2.4.20`, AGP `8.12.2` → `8.13.2`. The
  facade compiles with language and API version 2.2 (`mv=[2,2,0]` in class
  metadata), so hosts on Kotlin 2.2 keep reading it. Kotlin 2.4 warns that
  Gradle 8.x is deprecated; moving to Gradle 9 needs AGP 9 and is left for a
  separate change.
- CI: `actions/setup-java` `v4` → `v6.0.1`, `gradle/actions/setup-gradle`
  `v4.3.1` → `v5.0.2`, both pinned by commit SHA. `setup-gradle` v6 is not
  taken: its caching moved to a proprietary component under separate terms.
- CI runs `go test -race` on the `dnsquery` package.

## [0.3.6] — 2026-10-04

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.31` → `v1.19.32` (16 upstream commits). No CVE fixes this time. The
  client-path fixes: a nil dereference when the context is cancelled while an
  h2 connection is being set up, half-close in sing-mux, the effective MSS now
  accounts for TCP options, and a race in anytls idle-session cleanup. The
  converter passes xhttp `extra.headers` through. Additive: `hash-key` for
  load-balance groups and a `congestion-controller` option for tun. Upstream
  changed the default tun stack to `mips`; `startTUN` always takes the stack
  from its `stack` argument, so callers keep the stack they pass. Dependencies
  that come along: `sing-tun` `0.4.24` → `0.4.27`, `sing` `0.5.7` → `0.5.8`,
  `sing-mux` `0.3.10` → `0.3.12`, `utls` `1.8.7` → `1.8.8`, `mieru` `3.37.0` →
  `3.38.0`, plus `gvisor`, `mipstack`, `metacubex/http`, `metacubex/cpu` and
  `netipx`. `golang.org/x/*` stay at the 0.3.5 versions; a source-mode
  `govulncheck` of the android/arm64 build reports nothing reachable.
  JNI/facade surface and `bridgeABI` (`3`) unchanged; all three ABIs rebuild
  clean and export the expected 11 symbols.

## [0.3.5] — 2026-09-27

Same mihomo `v1.19.31` as 0.3.4; toolchain, dependency and packaging fixes.

### Security
- `golang.org/x/net` `0.35.0` → `0.59.0` and `golang.org/x/text` `0.22.0` →
  `0.42.0` (dragging `x/crypto` to `0.57.0` and `x/sys`, `x/sync`, `x/term`
  along). A source-mode `govulncheck` of the android/arm64 build reached four
  advisories through our call graph: GO-2026-5026, GO-2026-4918 (HTTP/2
  transport infinite loop on a bad `SETTINGS_MAX_FRAME_SIZE`), GO-2025-3503
  (proxy bypass via IPv6 zone IDs) and GO-2026-5970 (`x/text` infinite loop).
  It now reports none reachable. These modules sat at mihomo's go1.20-era
  pins in every earlier release.

### Changed
- Built with Go `1.27` (was `1.25`, which left support when 1.27 shipped).
  `go.mod` now declares `go 1.26.0`, the floor the new `golang.org/x/*`
  require, and pins `godebug default=go1.20` so runtime GODEBUG defaults
  (TLS, x509, net/http) stay at the level upstream mihomo builds with.
- The EasyTier outbound is compiled out (`no_easytier`), same as Tailscale
  (`no_tailscale`): 0.3.4 grew `libclash.so` by ~11 MB per ABI for a
  mesh-VPN outbound nothing on our side uses, most of it an embedded
  6.9 MB WebAssembly core plus the wazero runtime. An `easytier` proxy in a
  config is now rejected with a "disabled by build tag" error, as a
  `tailscale` one already was.
- `build-native.sh` defaults to the release tag set
  (`with_gvisor,cmfa,no_tailscale,no_easytier`), so CI and local builds
  compile what ships. Until now only the release workflow dropped Tailscale.

### Fixed
- The CI `go-vuln` job scanned nothing. Every Go file is gated by
  `//go:build android && cgo`, and the job ran on the host GOOS, so
  `govulncheck ./...` loaded zero packages and passed vacuously. It now scans
  the android/arm64 build with the release tags, with `govulncheck` pinned
  to `v1.8.0` so an upstream release cannot again demand a newer toolchain
  mid-cycle. golangci-lint `v2.7.2` → `v2.14.0` for the new `go` line.

## [0.3.4] — 2026-09-27

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.30` → `v1.19.31` (51 upstream commits). No CVE fixes this time; the
  client-path fixes are hysteria v1 UDP handling restored and hysteria2 UDP
  sessions closed with their connection, a VLESS decryption cleanup panic, a
  nil dereference in WireGuard init, split-DNS over a tailnet peer failing
  silently in tsnet mode, `DomainSet` wildcard matching with overlapping
  rules, IPv6 URLs in xhttp, and the OpenVPN tls-auth HMAC digest derived from
  `auth` instead of hard-coded SHA-1. A sweep of "close connection after error
  handling" fixes across doq, mkcp, snell, kcptun, tuic and sudoku, plus
  lower gVisor/mipstack memory use. Additive: EasyTier outbound, `stack: mips`
  for tun (reachable through the existing `stack` string of `startTUN`),
  ZeroTier `identity-secret`. New indirect deps `easytier-go` and
  `metacubex/wazero` ride in with EasyTier; the YAML library moves to
  `go.yaml.in/yaml/v3`; `sing-tun` `0.4.22` → `0.4.24`, `mieru` `3.35.0` →
  `3.37.0`, `tailscale` to v1.102.3, `gvisor`, `sing-quic`,
  `sing-shadowsocks{,2}` and `amneziawg-go` come along. JNI/facade surface and
  `bridgeABI` (`3`) unchanged; all three ABIs rebuild clean and export the
  expected 11 symbols.

### Fixed
- A core crash no longer erases its own traceback. `captureStdFd` redirects fd
  2 into a pipe drained by a goroutine in the same process, so a fatal signal
  killed the reader before the runtime's traceback could be forwarded — every
  segfault reached logcat as nothing but the Zygote's `signal 11` line, with no
  tombstone (the Go runtime handles the signal itself, so debuggerd never sees
  it). `debug.SetCrashOutput` now points the runtime at `crash.log`, written
  next to the file-log sink and therefore in the consumer's external files dir,
  where it survives the process and can be pulled with `adb`.

## [0.3.3] — 2026-08-17

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.29` → `v1.19.30` (83 upstream commits). Security-relevant:
  **CVE-2026-56862** in `crypto/tls` (via `metacubex/tls` `0.1.7` → `0.1.8`).
  Two fixes land directly on our client path — the sing_tun UDP DNS-hijack
  path sent zero-filled or stale packets whenever a reply's uncompressed size
  exceeded `SafeDnsPacketSize` (`PackBuffer` reallocating out from under the
  send buffer), and Tailscale no longer fails to recover after the network
  comes back. The rest is DNS correctness (echo EDNS0 opt, truncate UDP
  replies to the client's advertised buffer, DNS initialized before NTP), a
  large sniffer rework (H2C/QUICv2 sniffing, cross-record ClientHello
  assembly, coalesced QUIC packets, no more waits on partial reads,
  connections stay open after a failed sniff), and additive outbounds
  (ZeroTier, AmneziaWG 3.0/3.1, anytls `client-metadata`, hysteria2
  `handshake-timeout`, an `ip-stack` option for wireguard/masque/openvpn).
  New indirect deps `metacubex/mipstack` and `metacubex/zerotier-go` ride in
  with ZeroTier; `quic-go` `0.59` → `0.61`, `sing-tun` `0.4.21` → `0.4.22`,
  `tailscale` to v1.102.2, `gvisor`, `mieru` `3.35.0`, `restls-client-go`
  `0.1.9` and `bart` `0.29.0` come along. JNI/facade surface and `bridgeABI`
  (`3`) unchanged; all three ABIs rebuild clean and export the expected 11
  symbols.
- CI and the release pipeline now pin Go `1.25` (was `1.23`); `govulncheck`
  requires it since `x/vuln` v1.6.0. `go.mod` still declares `go 1.20`.

## [0.3.2] — 2026-07-19

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.28` → `v1.19.29`. Upstream is predominantly additive protocol work
  (JLS and restls for vmess/vless/trojan/shadowsocks/anytls/snell, shadowquic
  outbound and listener, OpenVPN TLS rekey and `tls-crypt-v2`, anytls 0.0.13),
  which pulls in two new indirect deps — `metacubex/jls-tls` and
  `metacubex/jls-quic-go` — and drops `metacubex/sing-shadowtls` after upstream
  reimplemented shadowtls in-tree. `metacubex/tailscale` rides along to
  `20260711142031`. JNI/facade surface and `bridgeABI` (`3`) unchanged; all
  three ABIs rebuild clean and export the expected 11 symbols.

## [0.3.1] — 2026-07-09

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.27` → `v1.19.28`. Picks up the crypto/tls fix for **CVE-2026-42505**
  (via `metacubex/tls` `0.1.6` → `0.1.7`) plus several remote-triggerable panic
  fixes — AmneziaWG receive-path slice-bounds OOB, masque dial panic, `rand.IntN`
  on a nil slice, and a `sing-mux` UDP-write bug. Rides along `sing-tun`
  `0.4.20` → `0.4.21`, `utls` `1.8.4` → `1.8.7`, `sing-mux` `0.3.10`,
  `restls-client-go` `0.1.8`, and `mieru` `3.34.0` dep bumps. The rest of
  upstream is additive outbound/listener features (`rematch` outbound, masque
  h3, openvpn peer-info, snell shadow-tls) outside our client path. The
  `dualStackDialContext` fallback-connection-leak fix touches our outbound
  dialing. JNI/facade surface and `bridgeABI` (`3`) unchanged.

## [0.3.0] — 2026-07-08

### Fixed
- resolveProcess JNI upcall no longer aborts the `:remote` process. On Android
  11+ package-visibility filtering the consumer's `getPackagesForUid()` can
  return an empty array, whose `.first()` throws across the JNI boundary; the
  native shim now null/exception-guards the `packageName` upcall
  (`native-lib.cpp`) and `jni_get_string` (`jni_helper.cpp`), returning an empty
  string instead of a `JNI DETECTED ERROR ... obj == null` SIGABRT crash-loop.

### Added
- `resolveProcess` may now return `"<uid>\n<package>"`; the Go resolver parses
  the leading uid into `metadata.Uid`, reviving mihomo UID-based rule matching. A
  plain package string (no newline) still works, so the parse is backward
  compatible.

### Changed
- **Breaking:** `bridgeABI` `2` → `3`. The `resolveProcess` return-string
  protocol gained the optional `uid\npackage` convention; a consumer emitting it
  against an ABI-2 `.so` would have its package silently misparsed, so the ABI
  gate refuses the mismatched pairing. Rebuild against the new facade. Bundled
  mihomo core unchanged (`v1.19.27`).

## [0.2.0] — 2026-07-07

### Added
- `startTUN` now takes an `mtu` parameter (Go export, C header, JNI, and Kotlin
  facade), so the caller sets the tun interface MTU instead of the hardcoded
  `9000`. `mtu <= 0` falls back to the previous `9000` default. Lets a consumer
  tune the MTU down for mobile/encapsulated paths where the jumbo default
  silently blackholes oversized packets.

### Changed
- **Breaking:** `bridgeABI` `1` → `2`. The `startTUN` native-boundary signature
  gained the `mtu` argument, so a consumer built against ABI 1 cannot load this
  `.so` (the facade/`.so` ABI check refuses the mismatch). Rebuild against the
  new facade. Bundled mihomo core is unchanged from `v0.1.5` (`v1.19.27`).

## [0.1.5] — 2026-06-17

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.26` → `v1.19.27`. Security release: fixes several remote-triggerable
  core crashes — QUIC sniffer out-of-bounds read (crash via a single UDP
  packet), Vision TLS filter OOB via a crafted `session_id`, Trojan UDP relay
  panic, and a socks4 unbounded allocation. The QUIC sniffer fix is the one
  relevant to our client path. Pulls in `age`/`sevenzip`/`brotli` indirect
  deps behind upstream's new `path-in-bundle` rule-providers and
  `age-secret-key` features. Upstream removed `global-client-fingerprint`
  (set `client-fingerprint` on the proxy instead); not used by our consumers.
  JNI/facade surface and `bridgeABI` unchanged.

## [0.1.4] — 2026-06-02

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.25` → `v1.19.26`. No CVE in this range; substance is
  OpenVPN/Snell/mieru/Tailscale work outside our outbound path. Rides along
  sing-tun `0.4.20`, quic-go, and metacubex/tls `0.1.6` dep bumps. JNI/facade
  surface and `bridgeABI` unchanged.
- Added Go build tag `no_tailscale` to the release build
  (`with_gvisor,cmfa,no_tailscale`). Drops the unused Tailscale mesh-VPN
  outbound stack, shrinking `libclash.so` by ~12 MB/ABI (~36 MB across the
  `.aar`).

### Added
- `metadata.json` release asset: machine-readable manifest declaring the
  bundled core (`mihomo vX.Y.Z`), `bridgeABI`, ABIs, and AAR SHA-256. The
  bundled core version is now also in the release title and the README
  version matrix, so consumers (and the planned in-app version picker) can
  see which core a wrapper release ships before downloading.

## [0.1.3] — 2026-05-29

### Changed
- Bumped bundled [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.24` → `v1.19.25`. Picks up the `net/http` CVE-2026-39825 fix and
  the vless xhttp h3 quic-dial panic fix; the JNI/facade surface and
  `bridgeABI` are unchanged.

## [0.1.0] — 2026-05-17

Initial public release.

### Added
- JNI bridge to [metacubex/mihomo](https://github.com/MetaCubeX/mihomo)
  `v1.19.24`, statically linked into `libclash.so` per ABI (arm64-v8a,
  armeabi-v7a, x86_64), built with Go tags `with_gvisor,cmfa`.
- `libmihomo-jni.so` per ABI, built via Gradle CMake from
  `src/main/cpp/{native-lib.cpp, jni_helper.cpp}`. Holds `JNI_OnLoad`
  that wires up the bridge callback function pointers.
- Kotlin facade `io.github.oviron.libmihomo.Clash` with 11 entry points
  (`invokeAction`, `quickSetup`, `startTUN`, `stopTun`,
  `setEventListener`, `getTraffic`, `getTotalTraffic`, `suspended`,
  `forceGC`, `updateDNS`, `bridgeABI`) and lambda-friendly overloads.
- Typed callback interfaces `TunInterface` (`protect`,
  `resolverProcess`) and `InvokeInterface` (`onResult`).
- `Clash.load(nativeLibDir: String)` explicit load step via
  `System.load(absolutePath)`. The path argument is the seam for
  runtime-pluggable versions.
- `Clash.isLoaded()` / `Clash.assertReady()` for explicit load-state
  introspection. Every facade method invokes `assertReady()`.
- `bridgeABI() = 1` runtime constant for facade ↔ `.so` compat check.
- `consumer-rules.pro` covers `Clash` + `TunInterface` +
  `InvokeInterface` + native-method wildcard so consumer R8 cannot
  strip JNI-referenced classes.
- `scripts/validate-jni-keep.sh` diffs JNI lookups in C/C++ sources
  against `-keep` rules. Wired into Gradle `preBuild`, so any build
  with mismatched coverage fails before a tag is cut.
- `assembleRelease` packages all three ABIs plus the Kotlin facade
  into a single `.aar`. Release artifacts: `.aar` + `.aar.sha256` +
  `.aar.asc` (detached GPG signature, key fingerprint
  `1139 C91B 6525 883E 6783 DCF0 4A94 DA48 8A4C 5033`).

### Notes
- Compiled binary is GPL-3.0 (mihomo static link). Bridge source in
  this repo is also GPL-3.0.
- Pinned toolchain: Go 1.20+ runtime, NDK `28.0.13004108`, AGP `8.12.2`,
  Kotlin `2.2.10`.
