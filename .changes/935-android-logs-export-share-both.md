### Export and Share hand over both logs, as two dated files

Export and Share each acted on the one visible tab: exporting inside the Logs
screen gave you the gateway log or the app log, never both, and Share pasted
the log as message text, which a chat app turns into an unsearchable wall and
which loses the other half of the report. A bug report about "the app cannot
reach the gateway" needs both sides, so asking the operator to switch tabs and
repeat the action is how half a report arrives.

Both actions now act on both logs, and the pair carries one timestamp so it is
recognisably one capture:

- `9router-go-logs-gateway-20261127-090051.txt`
- `9router-go-logs-app-20261127-090051.txt`

**Export writes to the device's Downloads folder.** Through MediaStore, which
needs no storage permission from API 29 (minSdk is 29), with `IS_PENDING` set
so a Downloads listing never shows a half-written log. The previous behaviour
- copy into the app's cache directory and toast the path - required an
`adb`-less operator to know where the cache was; it is now in a folder they can
see.

**Share sends two attachments**, `ACTION_SEND_MULTIPLE` with `EXTRA_STREAM`,
not `EXTRA_TEXT`. A `file://` Uri throws `FileUriExposedException` from API 24,
so the files are copied into `<cacheDir>/log-export` and handed out through a
`FileProvider` declared with `grantUriPermissions` and scoped to that directory
alone (`res/xml/file_paths.xml`): a provider rooted at the cache or at
`filesDir` would let a receiving app read the gateway's SQLite database, its
JWT secret and its machine id through a guessed path.

`LogTab` lost its per-tab export name, export strings and share subject: both
actions act on the pair, so the caller no longer holds a tab when it needs
them.

Verified on device: Export produced both files in `/sdcard/Download/` with the
same stamp (98 KB app, 571 KB gateway), Share produced both in
`cache/log-export/` with the same stamp and opened the chooser. Type-checks and
`assembleDebug` pass.
