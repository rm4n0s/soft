# Glutter issues

What Soft works around in Glutter (CLAUDE.md "Glutter"), so that it can be fixed in Glutter later.
Each workaround is marked in the code with a `// Glutter:` comment.

## A selection in a reversed scroll view

- **Broken**: inside a `SelectionArea`, a mouse drag over a text of a `SingleChildScrollView` or a
  `ListView` with `Reverse: true` selects other texts (those of the place the text would have
  without the reversal): in the failure dialog, a drag over "Tag: …" selected the sentence above.
- **Workaround**: `internal/gui/dialogs.go` (the failure's details scroll forward, from their Tags)
  and `internal/gui/programs.go` (`buildProgress`: the output panel scrolls forward and is moved to
  its last line after each frame).
- **Fix in Glutter**: the selection's geometry of a reversed viewport takes the reversal into
  account, as its painting does.

## A right click after Select all

- **Broken**: on Linux, after "Select all" of a `SelectionArea`'s menu, the next right click finds
  no selection under the pointer (the delegate's `SelectionRects` stay empty after `SelectAll`), so
  it collapses the selection and the menu has no "Copy". Ctrl+C after Select all copies everything.
- **Workaround**: none in Soft; the guide says to select with the mouse, and that Ctrl+C copies
  after Select all.
- **Fix in Glutter**: `SelectAll` updates the selection geometry (its rectangles), as a drag does.

## The text copied from several texts

- **Missing**: the text a `SelectionArea` copies from several `Text` widgets is their texts joined
  with nothing between them ("v1.0.0DangerousBy Claude…"), as in Flutter.
- **Workaround**: none in Soft.
- **Fix in Glutter**: a line break between texts that are on different lines (and a space between
  those on one line), as a browser copies a selection.

## An app on a real iPhone or iPad

- **Broken**: every Glutter app aborts at launch on a real iPhone (found on iOS 18.7.3, Glutter
  v1.17.16; v1.17.17 has the same code): `NewSwapchain` in `internal/gpu/metal/swapchain_darwin.go`
  calls `setAutoresizingMask:` on its `CAMetalLayer`, an AppKit method that iOS does not have
  (`NSInvalidArgumentException: unrecognized selector`). The iOS Simulator tolerates it, so Soft's
  Simulator proof passed.
- **Workaround**: none in Soft: the call is in the app that `glutter-ios` builds, and Soft installs
  it as it is.
- **Fix in Glutter**: call `setAutoresizingMask:` only on macOS (or when the layer responds to it),
  and on iOS keep the layer's frame at its view's bounds when the swap chain is configured. Both
  were tried in a scratch copy of Glutter v1.17.16, and the iPhone then showed the app.

