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

### Automated simulator check

Run **Reader device checks** from GitHub Actions on a trusted branch. Choose one platform or both. If the Apple silicon queue is unavailable, select the standard Intel runner for iOS. The two jobs build the checked-out source for the iOS simulator and the Android emulator, start a local Open LMS with disposable PostgreSQL, then check the same two courses against the web API. No signing identity, external account or production LMS is used.

The test pairs the app and downloads two pages. A loopback proxy disconnects the app from Open LMS while the learner marks the pages read and restarts. The web API must still show both pages as incomplete. The test then reassigns the second course and restores the connection. On reopening, the first course must be complete and the second must request another download. The proxy counts one acceptance and one rejection, including after a manual sync on Android. This simulates loss of the LMS connection. Airplane mode and distribution builds still need hardware testing.

On Android, Maestro drives the reader through its visible controls. On iOS keep Xcode's default local simulator signing enabled for Keychain access. No Apple distribution certificate is needed. The disposable simulator build uses `e2e/simulator.tsx` to pair, download and queue pages directly through the native storage and network modules. It verifies SQLCipher contents after process termination. On the final launch it mounts the normal reader, waits for automatic sync without calling it, then checks both saved states. This covers iOS storage and reconnection. It does not test tapping through the iOS interface. The test entry point is excluded from the regular app.

For local runs use a disposable simulator, checkout and database. The Android download flow clears the app's data. Follow the [workflow](../.github/workflows/reader.yml) to generate local TLS files and build and install the app. Run `python3 mobile/e2e/run.py` from the root with `READER_TLS` pointing to those files, `DATABASE_URL` set, and the Go binary in `bin/open-lms`. For Android put Maestro on PATH. For iOS set `READER_IOS_SIMULATOR` to a fresh simulator UDID and `READER_IOS_APP` to the disposable app built with the test entry point. Never ship that build. The Android test project trusts a temporary CA for localhost only. Discard that generated project after the run.
