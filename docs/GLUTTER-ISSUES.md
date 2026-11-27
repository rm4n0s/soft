# Glutter issues

What Soft works around in Glutter (CLAUDE.md "Glutter"), so that it can be fixed in Glutter later.
Each workaround is marked in the code with a `// Glutter:` comment.

## The tray's availability

- **Missing**: package `desktop` does not export the Tag of the error `TrayUnavailable` (it is the
  unexported `tagTrayUnavailable`), and has no way to ask whether the desktop shows tray icons before
  a `SystemTray` is placed.
- **Workaround**: `internal/gui/tray.go` (`trayWatch.report`): the app's error reporter matches the
  Tag by its text, `"TrayUnavailable"`, and tells the app's state, which then shows a hidden window
  and disables the tray's switch.
- **Fix in Glutter**: export `desktop.TagTrayUnavailable`, and add `desktop.TrayAvailable(ctx, bc)
  (bool, error)` (is a `StatusNotifierWatcher` on the bus), so that an app can say "no tray on this
  desktop" before the user turns the tray on.
