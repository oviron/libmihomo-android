# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through **GitHub Private Security Advisories**:
https://github.com/flint-proxy/libmihomo-android/security/advisories/new

GitHub Security Advisories provide a private, HTTPS-encrypted channel and
coordinated disclosure without relying on RSA-4096 PGP email encryption. If you
cannot access GitHub, contact **awdonkin@gmail.com** with subject prefix
`[libmihomo-android security]` to arrange an alternative channel.

## Response SLA

- Acknowledgement of receipt: **within 72 hours**.
- Triage and severity classification: within 7 days.
- Fix or detailed mitigation plan: within 30 days for high/critical, 90 days for medium/low.

## Scope

This repository ships a JNI bridge to
[flint-proxy/mihomo](https://github.com/flint-proxy/mihomo). Vulnerabilities in
the bridge code (`src/main/jni/core/`) and the build pipeline are in scope.
Report issues inside the core to flint-proxy/mihomo, or to
[MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) if the original has
them too.

## Supported versions

Only the latest tagged release is supported. Prereleases
(any tag other than `v<mihomo>-flint.<n>`) are not supported.

## Release signing

Each release `.aar` is signed with both:

- **Hybrid Ed25519 + ML-DSA-65 (FIPS 204)** detached signature (`.aar.sig`),
  verified against `oviron-signing-hybrid.pub` using `tools/sign-aar`:
  ```sh
  (cd tools/sign-aar && go run . -verify -pub ../../oviron-signing-hybrid.pub /path/to/libmihomo-android-vX.Y.Z.aar)
  ```
- **OpenPGP RSA-4096** detached signature (`.aar.asc`), kept alongside
  `.aar.sig` for transition compatibility and verified against
  `oviron-signing.pub.asc` (fingerprint
  `1139 C91B 6525 883E 6783 DCF0 4A94 DA48 8A4C 5033`).

During the transition window, bootstrap trust in `oviron-signing-hybrid.pub`
and `tools/sign-aar` from a trusted tag or commit, or verify `.aar.asc`
against the maintainer's OpenPGP key (`keys.openpgp.org`) alongside
`.aar.sig` on initial verification.
