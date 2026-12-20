# Privacy policy – Roster iOS app

*Last updated: 20 December 2026*

The Roster iOS app ("Roster RMM") is a client for a **Roster server that you or your
organisation operate yourself**. The developer of the app does not run any server for it
and receives no data from it.

## What the app processes

- **Server address, user name and password** that you enter to sign in. The password is
  sent only to the server address you entered, to sign in. It is not stored.
- An **API token** issued by your server after sign-in. It is stored in the iOS
  **Keychain** on your device and sent only to your server.
- **Data shown by your server**, for example device names, status, checks and terminal
  output. The app displays this data. It does not store it permanently and does not pass it
  to anyone else.
- **Face ID / Touch ID** (optional, for the app lock) is handled entirely by iOS. The app
  only learns whether unlocking succeeded and never receives biometric data.

## What the app does not do

- No analytics, crash reporting or advertising SDKs
- No tracking and no advertising identifier
- No data is transmitted to the developer or to third parties. The app talks only to the
  server address you enter.

## Responsibility for server data

The operator of the Roster server you sign in to (usually your own company) is responsible
for the data stored there. The [Roster server](https://github.com/boonkerz/roster) itself is
self-hosted open-source software.

## Deleting your data

Signing out in the app (**More → Sign out**) removes the token from the Keychain. Deleting
the app removes all data it stored locally. Your server's administrator can also revoke API
tokens on the server.

## Contact

Thomas Peterson. Questions about this policy:
[GitHub issues](https://github.com/boonkerz/roster/issues).
