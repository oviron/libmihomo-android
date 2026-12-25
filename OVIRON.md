# The line `oviron-compat`

Branch `oviron-compat` builds this library on the layer `compat` of
[oviron/mihomo](https://github.com/oviron/mihomo) in place of
`metacubex/mihomo`: the line for daily use. The other line, `oviron-full`, does the same
with the layer `full`.

| Line | mihomo | Adds to the main line |
|---|---|---|
| `oviron-compat` | layer `compat` | the TLS fingerprints of [oviron/utls](https://github.com/oviron/utls) and fixes of compatibility with Xray-core servers |
| `oviron-full` | layer `full` | that, and the client side of everything else an Xray-core 26.12.22 server offers |

A line is a main-line release tag plus one commit: two `replace` lines in
`src/main/jni/core/go.mod`, `go.sum`, one line of `release.yml` and this file.
A replace in a dependency does not reach this module, so the uTLS replace is
repeated here rather than inherited from oviron/mihomo. Everything else is the
main-line release underneath: the JNI/facade surface and `bridgeABI`. The main
line (`main`, plain `vX.Y.Z` tags, `CHANGELOG.md`, the version matrix in
`README.md`) does not change; this file is the changelog of the line.

## Releases

| Tag | Main-line base | mihomo core | uTLS | bridgeABI |
|---|---|---|---|---|
| `v0.3.14-compat.1` | `v0.3.14` | `oviron/mihomo` `v1.19.34-compat.1` | `oviron/utls` `v1.9.0-oviron.3` | 3 |
| `v0.3.14-compat.2` | `v0.3.14` | `oviron/mihomo` `v1.19.34-compat.2` | `oviron/utls` `v1.9.0-oviron.4` | 3 |
| `v0.3.17-compat.1` | `v0.3.17` | `oviron/mihomo` `v1.19.34-compat.2` | `oviron/utls` `v1.9.0-oviron.4` | 4 |
| `v0.3.18-compat.1` | `v0.3.18` | `oviron/mihomo` `v1.19.34-compat.2` | `oviron/utls` `v1.9.0-oviron.4` | 4 |
| `v0.3.19-compat.1` | `v0.3.19` | `oviron/mihomo` `v1.19.34-compat.2` | `oviron/utls` `v1.9.0-oviron.4` | 4 |
| `v0.3.20-compat.1` | `v0.3.20` | `oviron/mihomo` `v1.19.34-compat.2` | `oviron/utls` `v1.9.0-oviron.4` | 4 |
| `v0.3.20-compat.2` | `v0.3.20` | `oviron/mihomo` `v1.19.34-compat.3` | `oviron/utls` `v1.9.0-oviron.5` | 4 |
| `v0.3.21-compat.1` | `v0.3.21` | `oviron/mihomo` `v1.19.35-compat.1` | `oviron/utls` `v1.9.0-oviron.5` | 4 |
| `v0.3.22-compat.1` | `v0.3.22` | `oviron/mihomo` `v1.19.35-compat.2` | `oviron/utls` `v1.9.0-oviron.5` | 4 |
| `v0.3.22-compat.2` | `v0.3.22` | `oviron/mihomo` `v1.19.35-compat.3` | `oviron/utls` `v1.9.0-oviron.6` | 4 |
| `v0.3.22-compat.3` | `v0.3.22` | `oviron/mihomo` `v1.19.35-compat.5` | `oviron/utls` `v1.9.0-oviron.6` | 4 |
| `v0.3.22-compat.4` | `v0.3.22` | `oviron/mihomo` `v1.19.35-compat.6` | `oviron/utls` `v1.9.0-oviron.6` | 4 |
| `v0.3.22-compat.5` | `v0.3.22` | `oviron/mihomo` `v1.19.35-compat.7` | `oviron/utls` `v1.9.0-oviron.6` | 4 |
| `v0.3.23-compat.1` | `v0.3.23` | `oviron/mihomo` `v1.19.36-compat.1` | `oviron/utls` `v1.9.0-oviron.6` | 4 |
| `v0.3.23-compat.2` | `v0.3.23` | `oviron/mihomo` `v1.19.36-compat.2` | `oviron/utls` `v1.9.0-oviron.6` | 4 |
| `v0.3.23-compat.3` | `v0.3.23` | `oviron/mihomo` `v1.19.36-compat.3` | `oviron/utls` `v1.9.0-oviron.6` | 4 |

Releases before the two lines were tagged `v<main line>-oviron.<n>` on one
branch: `v0.3.14-oviron.4` carried the layer `compat`, `v0.3.14-oviron.3` the
layer `full`, and the ones before them only the fingerprints.

## What differs from the main line

As of `v0.3.23-compat.3`, compared with `v0.3.23` (`metacubex/mihomo`
`v1.19.36`, `metacubex/utls` `v1.9.0-alpha.1`):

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
  (Firefox 158) in normal browsing mode; the main line sends Firefox 148. Both
  carry an X25519MLKEM768 key share. Over REALITY, mihomo sends the
  post-quantum key share only with `reality-opts.support-x25519mlkem768:
  true`, as on the main line.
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

The details are in
[FORK.md](https://github.com/oviron/mihomo/blob/compat/FORK.md) and
[FORK-COMPAT.md](https://github.com/oviron/mihomo/blob/compat/FORK-COMPAT.md)
of oviron/mihomo.

## Tags and releases

A line release is tagged `v<main-line version>-compat.<n>`. `<n>` counts the
releases of the line on the same main-line base and starts again at 1 on a new
one.

`release.yml` is the main-line workflow with one line changed: the core version
in `metadata.json` is the tag of oviron/mihomo, not the upstream version it
replaces, so that a consumer can tell the builds apart. The hyphen in the tag
makes the workflow publish a pre-release, so GitHub never marks a line release
Latest and `releases/latest` keeps pointing at the main line. The assets are
named after the tag as usual (`libmihomo-android-v0.3.14-compat.2.aar` with
its `.sha256`, `.asc` and `.metadata.json`) and are signed with the same key.
Under SemVer the suffix ranks below the base version, so a tool that follows
SemVer never moves a consumer from `v0.3.14` to a line release: to use a line,
pin the exact tag.

The workflow fills the release body with generated notes. Replace them with the
"What differs from the main line" section above:

```sh
gh release edit vX.Y.Z-compat.N --notes-file notes.md
```

## A new release of the line

The line stays one commit. For a new main-line release move it onto the new
tag; for a new oviron/mihomo or oviron/utls release change the `replace`:

```sh
git fetch origin --tags
git switch oviron-compat
git rebase --onto vNEW vOLD        # only for a new main-line release
(cd src/main/jni/core && go mod tidy)
```

If `go.sum` conflicts, take the main-line file
(`git checkout vNEW -- src/main/jni/core/go.sum`), run `go mod tidy` to put the
oviron lines back, then `git add` and `git rebase --continue`.

Then, as for a main-line release (`MAINTENANCE.md`): build all three ABIs, check
the 11 JNI exports, run the host tests. Also check that the built library
carries the fork:

```sh
go version -m src/main/jniLibs/arm64-v8a/libclash.so | grep oviron
# Expected: => github.com/oviron/mihomo v1.19.36-compat.3 and => github.com/oviron/utls v1.9.0-oviron.6
```

Update the table and the comparison above, amend the commit, and publish.
`ci.yml` runs on `main` and on pull requests only, so start it on the branch by
hand and tag once it is green:

```sh
git commit --amend
git push --force-with-lease origin oviron-compat
gh workflow run ci.yml --ref oviron-compat
git tag vX.Y.Z-compat.N
git push origin vX.Y.Z-compat.N
```

Earlier tags keep the commits they point at.
