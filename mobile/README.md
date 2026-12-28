# Open LMS Reader

The Expo project targets iOS and Android. This first version has a Vietnamese interface and saves the text of unlocked page lessons. Use the browser for rich media, interactive packages, live sessions, quizzes, surveys and assignments.

## Build

Use a recent Node.js 22 or 24 installation. From this directory run `npm ci`, `npm run check` and `npm run bundle`. Run `npx expo prebuild --no-install` to generate the native projects locally. Build with `npm run android` on a machine with the Android SDK and JDK or `npm run ios` on macOS with Xcode and CocoaPods. Use an application build with the SQLCipher plugin enabled. The app checks that the plugin is available before saving a lesson. Replace the example application IDs before distribution.

## Use on a personal device

1. Log in on the web, open the account menu and choose **Offline reader**. Create a pairing code and enter it into the app along with the HTTPS origin of the same branch. A code grants access to a reader for the remaining life of that web session, up to 14 days. Generating another code replaces it. Signing out on the web or disconnecting the reader revokes online access.
2. Tap a course to download its unlocked pages. Read a page and mark it complete. The app commits pending progress locally before contacting the server. It retries on reconnect, when reopened, periodically while in the foreground and on manual sync. Download again as ordered lessons become available.
3. If the code expires, pair again with the same account and origin to retain pending work. A new course assignment or publication invalidates old submissions. Reload and read the updated page. Replayed successful requests cannot increment progress twice.
4. Erase local data on the device before changing accounts or handing it over. This also erases unsent progress. Remote revocation cannot erase downloaded copies. The SQLCipher key and pairing token are kept in SecureStore.

## Device acceptance check

Pair, download, turn on airplane mode, finish a page and restart the app. Reconnect and verify the course on the web. Repeat after account disablement and after reassignment. Verify that the new enrollment gets no credit. Test erasure and pairing on both platforms before releasing signed builds.
