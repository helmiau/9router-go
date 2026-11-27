### The log screen reads the log it names, and its level chips work

Four defects on the Logs screen, and the first hid the other three by making
the screen look legitimately empty.

**Wrong path.** `LogReader.logFile` read `<filesDir>/gateway.log`. The gateway
writes to `DATA_DIR`'s log, which on Android is `<filesDir>/data/gateway.log`
(`GatewayLaunch.logFile`). The page therefore said "No log yet" over a log that
was 500 KiB, and Refresh could not change that. Measured with
`run-as go.ninerouter.app ls -l files/data/` against `files/`.

**The level chips were not checkable.** `com.google.android.material.chip.Chip`
with no `style` defaults to an *assist* chip, which cannot be checked, so a tap
changed nothing, `setOnCheckedStateChangeListener` never fired, and every level
filter behaved as "All". They are `Widget.Material3.Chip.Filter` now, and the
initial `android:checked="true"` on "All" holds.

**The Refresh button printed over the log.** The page was a `FrameLayout` with a
`match_parent` ScrollView and a bottom-gravity button: the button covered the
last visible lines, and with the scroll `GONE` on an empty filter it rose into
the message. It is a single vertical stack now (count, message, weighted scroll,
button), and `renderState` no longer hides the scroll row, because hiding the
weighted row is what let the button move.

Verified on device: Gateway tab shows 1162 of 1162 lines with real content,
Error narrows to `0 of 1162` and shows "No line matches this filter", "All"
restores, Refresh re-reads, the App tab shows 834 lines from `app.log`, Export
writes `app-log.txt` (95 KB) to the cache directory, Share opens the chooser
with the log text, and Clear asks first.
