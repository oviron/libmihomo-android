# Security policy

## Reporting a vulnerability

Report vulnerabilities privately through **GitHub Private Security Advisories**:
https://github.com/oviron/libmihomo-android/security/advisories/new

GitHub Security Advisories provide a private, HTTPS-encrypted channel and
coordinated disclosure without relying on RSA-4096 PGP email encryption. If you
cannot access GitHub, contact **awdonkin@gmail.com** with subject prefix
`[libmihomo-android security]` to arrange an alternative channel.

## Response SLA

- Acknowledgement of receipt: **within 72 hours**.
- Triage and severity classification: within 7 days.
- Fix or detailed mitigation plan: within 30 days for high/critical, 90 days for medium/low.

## Scope

This repository ships a JNI bridge to upstream
[metacubex/mihomo](https://github.com/MetaCubeX/mihomo). Vulnerabilities in
the bridge code (`src/main/jni/core/`) and the build pipeline are in scope.
Issues inside upstream mihomo should be reported to that project directly.

## Supported versions

Only the latest tagged release is supported. Prerelease tags
(`v0.X.Y-rc.N`) are not supported.
