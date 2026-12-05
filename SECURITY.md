# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue for security problems that could be
exploited before a fix is available (for example remote code execution,
authentication or authorization bypasses, or anything affecting the agent
update path).

Report them privately through GitHub instead:

**[Report a vulnerability](https://github.com/boonkerz/roster/security/advisories/new)**
(Security tab → *Report a vulnerability*)

Please include the affected version or commit, file and line references if you
have them, the impact, and steps to reproduce. You will get an answer within a
few days; fixes are released as soon as possible and credited in the changelog
unless you prefer otherwise.

Low-severity hardening suggestions may be filed as regular issues.

## Supported versions

Only the latest release receives security fixes. Agents update themselves from
the server, so updating the server rolls fixes out to the fleet.

## Verifying downloads

Every release carries `SHA256SUMS` (and `SHA256SUMS-darwin` for the macOS
viewer/tray). Check a download with:

```sh
sha256sum -c --ignore-missing SHA256SUMS
```
