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

## Step 11.6: a private repository of a real profile, and updating Soft

What only a real GitHub account, a real token and your own git access can show: a private
repository listed, read and installed. You need a private repository of yours with the topic
`soft-app`, a `soft.toml` and a `go.mod`, a fine-grained token that can read its contents and
metadata, and git access to it (an SSH key with `url."git@github.com:".insteadOf`, or
`gh auth setup-git`). The token is stored in your session's keyring as
"Soft: GitHub token of <login>"; the list is kept in a folder of its own:

```sh
go build -o /tmp/soft ./cmd/soft
export SOFT_STATE_DIR=$(mktemp -d)                 # Soft's list for this check only
/tmp/soft profile add --token <your login>         # paste the token; "added profile <login> (with a token)"
/tmp/soft profile                                  # rm4n0s "no", <login> "yes (private repositories too)"
/tmp/soft search                                   # your private repository is listed, with its apps from soft.toml
/tmp/soft install github.com/<login>/<repository>  # git fetches it with your own access; it installs
go env GOPRIVATE                                   # unchanged: Soft gives GOPRIVATE to its own runs only
/tmp/soft profile remove <login>                   # the keyring item is gone ("seahorse" or "kwalletmanager")
rm -r "$SOFT_STATE_DIR"
```

Then Update Soft: with Soft's programs installed by Soft (`soft install github.com/rm4n0s/soft`,
`all`), run `soft update --check`, and when it finds a newer Soft, open `gsoft`: the banner on
Programs says so, and "Update Soft" updates `soft`, `tsoft` and `gsoft`. Say whether each line
did what it says, and paste the text of any failure as "Copy" put it on the clipboard.

## Step 14.1: the token of a profile on the real keyring
- In `gsoft`, edit the profile rm4n0s, paste a new token and Save. Expect: a line "Saving the profile… The keyring may ask for its password" (and the keyring's password window if it is locked), then the chip "rm4n0s · token".
- Under the chips, expect "rm4n0s: its token reads 5 private repositories" and 12 repositories listed. If it says the token reads none, give the token access to the private repositories (fine-grained: Repository access and Metadata: read; classic: the `repo` scope).
- Quit and start `gsoft` again: the chip still says "· token". `soft profile` says `yes` for rm4n0s.

## Step 16.1: an app bundle, the Keychain and Terminal on a real Mac

The automatic tests write bundles into temporary folders, use a keychain of their own and never
start Terminal; these need the real Mac.

1. **An app bundle**: `go run ./cmd/soft install github.com/rm4n0s/soft/cmd/gsoft@latest`. Expected:
   `~/Applications/Soft.app` with Soft's icon in the Finder, Launchpad and Spotlight; it opens gsoft.
   Remove it with `soft remove gsoft` if you do not keep it.
2. **The Keychain**: `go run ./cmd/soft key set`, then `go run ./cmd/soft key`. Expected:
   "stored"; Keychain Access shows `soft.claude-api` in the login keychain. `soft key remove`.
3. **Terminal**: `go run ./cmd/soft open <a command-line program Soft installed>`. Expected: macOS
   asks once whether Soft may control Terminal; then a Terminal window runs the program and waits
   for Enter.


## Step 17.7: a real iPhone or iPad, a real Apple ID

The automatic tests use a fake Xcode, a fake `glutter-ios` and a keychain of their own, and the
proof (`scripts/ios-sim-proof.sh`) uses a Simulator; these need your own device and Apple ID. You
need Xcode with your Apple ID added (Xcode > Settings > Apple Accounts; a free one works), the
iPhone or iPad connected by cable, trusted, with Developer Mode on, and a Glutter application
whose `soft.toml` has `platforms = [..., "ios"]` and an `id` such as `io.github.you.app` (below,
`<module>`; push a tag, or use `@<branch>`). The list is kept in a folder of its own:

```sh
go build -o /tmp/soft ./cmd/soft
export SOFT_STATE_DIR=$(mktemp -d)       # Soft's list for this check only
/tmp/soft ios devices                    # your device, "ready", and the Simulators
/tmp/soft ios team                       # the team of your Apple Development certificate
/tmp/soft ios install <module>           # the question names glutter-ios, its version, the team and your device; answer y
/tmp/soft ios list                       # the app, its version, its label and id, and when its profile ends
/tmp/soft ios open <name>                # the first time: trust the developer on the device
                                         # (Settings > General > VPN & Device Management), then run it again
/tmp/soft ios install <module>@<an older or newer version>   # "updated … -> …": the data of the app is kept
/tmp/soft ios update --check             # nothing outdated, no profile about to end
/tmp/soft ios remove <name>              # gone from the device
rm -r "$SOFT_STATE_DIR"
```

Say whether each line did what it says, whether the app's name and icon on the Home Screen are
those of its `soft.toml`, and paste the text of any failure. The same can be done in `tsoft`
(Phones) and `go run -tags debug_mode ./cmd/gsoft` (the Phones page), with `SOFT_STATE_DIR` set
the same way.
