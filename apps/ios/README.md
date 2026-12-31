# Open Wallet for iPhone

This is a native, online-only SwiftUI client for a self-hosted Open Wallet server. No web views, web assets, external SDKs, bank login or public endpoint are required. Build it yourself under the repository’s AGPL-3.0-only license.

The interface follows the shared [design language](../../docs/design-language.md) using iOS 26 Liquid Glass. It has glass panels over a near-black canvas with ambient glows, and huge Onest figures. Green means positive and red means negative or losing money: net worth, monthly savings, budgets left and each account's value or gain. It follows the system light or dark appearance. The bundled [Onest](https://github.com/googlefonts/onest) variable font is licensed under the [SIL Open Font License](App/Fonts/OFL.txt).

## Build and sign

Use a Mac with Xcode 26 or newer, the iOS 26 SDK and [XcodeGen](https://github.com/yonaskolb/XcodeGen). The deployment target is iOS 26. From the repository root:

```sh
brew install xcodegen
cd apps/ios
xcodegen generate
open OpenWallet.xcodeproj
```

Choose the **OpenWallet** scheme and an iPhone simulator. **Product → Test** runs the XCTest target; **Product → Run** launches the app. Or, from `apps/ios/`, select an installed simulator name:

```sh
xcrun simctl list devices available
xcodebuild -project OpenWallet.xcodeproj -scheme OpenWallet \
  -destination 'platform=iOS Simulator,name=iPhone 17' test
```

For a physical iPhone, add your Apple account in Xcode Settings, connect and trust the phone, and enable Developer Mode if prompted. Select the app target’s **Signing & Capabilities**, choose your team, keep automatic signing on and replace the sample bundle identifier with a unique identifier you control. Do the same for the tests if running them on the phone. Select the phone and Run. Keep signing identities and profiles local. Regenerating the project from `project.yml` replaces changes made in Xcode. Keep a stable team and identifier to retain Keychain access across builds.

## Connect, pair and disconnect

1. On the home LAN or private VPN, use a trusted HTTPS reverse proxy serving `/api/v1` directly. Verify the hostname, port, DNS and route from the iPhone. Use a certificate valid for that hostname, with a complete chain trusted by iOS. For a private CA, independently verify the CA before installing its **public** root profile and enabling trust under **Settings → General → About → Certificate Trust Settings**. Never copy private keys onto the phone. Do not disable certificate validation, expose the server publicly or route through a redirecting login portal.
2. Enter only the final origin, for example `https://wallet.home.arpa:8443`. Generate a single-use pairing code in the signed-in web app, enter it in the iPhone app, then check the destination before sending. Allow Local Network access so iOS can reach your server. If denied, check **Settings → Privacy & Security → Local Network**.
3. Verify the returned username and server before confirming. Cancel unexpected pairings and revoke the newly issued device grant in the web app. The server, username and token are saved together in a non-synchronizing, device-only Keychain item accessible while unlocked. No code is saved. Requests use an ephemeral URLSession without cookies, shared credentials, HTTP caching or redirects.
4. **Personal** shows attributed totals. Select a space for full totals, native balances, budgets, goals and transactions. Report dates do not filter history. The app reloads permissions on refresh and after returning from the background. Owners and editors can enter income and expenses. Use the account currency, a positive decimal without thousands separators, and the intended booking date. Manage other ledger actions in the web app.
5. A connection failure hides financial data. **Reconnect** only reads. If a save was not confirmed, inspect history first, then explicitly **Retry** to resend the exact entry and ID in the original writable space, or discard the retry details. Nothing is queued to disk or replayed automatically. Quitting or forgetting the device loses unsent forms and retry details; check history before entering a replacement.
6. If the iPhone has a passcode, the pairing is protected with **Face ID or Touch ID** by default, with the passcode as fallback. The Keychain item then needs authentication to be read. The app also locks whenever it goes to the background and hides balances until you unlock. An open entry form keeps its input. Turn this off under **Paired device → Require Face ID**; changing it asks for authentication. Pairings saved by older versions are moved under this protection at the next unlock. iOS deletes protected items when the iPhone passcode is turned off. The app then explains this; revoke the device in the web app and pair again.
7. Revoke the device in the web app to invalidate its token. A `401` on the next authenticated request clears the local pairing and returns to setup. **Forget this device** deletes the local Keychain item; it does not revoke the server grant. Use both when retiring a device.

The dashboard shows the server's latest matching English headlines for your holdings. Use **Refresh** to reload them. Tapping a headline opens the publisher's HTTPS link. Manage matching terms in the web app under **Settings → Portfolio news**. No portfolio details are sent to publishers for matching.

## Verification

`swift test` from `apps/ios/` with Swift 6.1 or newer on Linux or macOS builds `Core/` and runs the same stubbed XCTest cases without a server. `Package.swift` is for these checks, **not** for launching the iOS app. Linux cannot validate SwiftUI or Keychain integration, signing or iPhone networking.

Before deploying, test on a physical iPhone on both LAN and VPN with synthetic data:

- Check invalid certificates, redirects and expired codes fail; cancel a pairing, then confirm a new one. Relaunch and verify Keychain restoration.
- Compare personal and shared reports, warnings, date selection, category limits, goal totals and multiple history pages with the server. Check read-only membership with a second user.
- Save income and expenses in an editable space. Interrupt connectivity during a save; verify the disconnected state, no automatic write on reconnect, and only one resulting entry after retry.
- Remove write permission, then revoke the grant in the web app. Refresh and confirm that write access disappears, then the pairing is cleared. Verify no previous balances appear after relaunch.
