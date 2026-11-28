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

## Step 6.1: the key in the real keyring

On your desktop (GNOME Keyring or KWallet running), with a test key (any text without spaces will do; it is not sent anywhere in this step):

```sh
go build -o /tmp/soft ./cmd/soft
/tmp/soft key                      # "No Claude API key is stored in the keyring."
/tmp/soft key set                  # type the key: nothing is shown while you type
/tmp/soft key                      # "A Claude API key is stored in the keyring."
/tmp/soft key remove               # "The key was removed from the keyring."
```

While the key is stored, it shows in your keyring's window (Seahorse, KWalletManager) as "Soft: Claude API key". Say whether each line did what it says, and whether the keyring asked to be unlocked when it was locked.


## Step 10.7: a real phone, a real SDK

The automatic tests use fake `adb`, `zipalign` and `apksigner`, fake Android tools and a fake
keyring; these need the real ones. You need the Android SDK (platform-tools, build-tools, ndk), a
Java JDK in `PATH`, a 64-bit phone with USB debugging on, and a Glutter application whose
`soft.toml` has `platforms = ["linux", "android"]` and an `id` such as `io.github.you.app` (below,
`<module>`; push a tag, or use `@<branch>`). The keyring is your session's (the signing key is
stored there as "Soft: Android signing key"); the list is kept in a folder of its own:

```sh
go build -o /tmp/soft ./cmd/soft
export SOFT_STATE_DIR=$(mktemp -d)       # Soft's list for this check only
/tmp/soft android devices                # your phone, "ready" (before you accept the prompt: "not allowed yet")
/tmp/soft android install <module>       # the question names glutter-android, its version and your phone; answer y
/tmp/soft android list                   # the app, its version, its label and id
/tmp/soft android open <name>            # the app starts on the phone, with its icon in the launcher
/tmp/soft android key export /tmp/soft-key.pem   # mode 0600; "ls -l /tmp/soft-key.pem"
/tmp/soft android install <module>@<an older or newer version>   # "updated … -> …": the data of the app is kept
/tmp/soft android remove <name>          # gone from the phone
rm -r "$SOFT_STATE_DIR" /tmp/soft-key.pem
```

Say whether each line did what it says, whether the app's name and icon on the phone are those of
your `soft.toml`, and the exact words of any failure. Optionally, the same in `go run ./cmd/tsoft`
(`p`) and `go run -tags debug_mode ./cmd/gsoft` (the Phones page), with `SOFT_STATE_DIR` set the same way.
Afterwards, remove "Soft: Android signing key" from your keyring if you do not keep it.
