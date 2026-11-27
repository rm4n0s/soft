# Manual checks

What only a real desktop shows. Each item names its step; run the command, look, and tell the
result, which is then recorded in the step's entry of `docs/IMPLEMENTED.md`.

## Step 4.4: the tray and the start at login on real desktops

The automatic tests use a fake desktop and a watcher of their own; these need the real panels.

1. **KDE Plasma** (or XFCE, Cinnamon): `scripts/isolated.sh --keep -- go run ./cmd/gsoft`, then in
   Settings turn on "Keep in the system tray". Expected: Soft's icon (a teal square with an arrow)
   appears in the panel; its menu has Show, Check for updates, Quit (and Update all when something is
   outdated); closing the window hides it; a click on the icon shows it again; Quit ends gsoft.
   Note: `--keep` keeps the run's folder; remove it afterwards (its path is printed).
2. **GNOME** with the AppIndicator extension: the same as 1. Without the extension: the switch says
   "This desktop shows no tray icons…" after it was turned on once, and the close button quits.
3. **Start at login** (on any desktop, with your real session): `go run ./cmd/soft install
   github.com/rm4n0s/soft/cmd/gsoft@latest`, then in gsoft's Settings turn on "Start at login",
   log out and in. Expected: gsoft starts, in the tray when the tray is on, else with its window.
   Turn the setting off again afterwards, and remove gsoft with `soft remove gsoft` if you do not
   keep it.
