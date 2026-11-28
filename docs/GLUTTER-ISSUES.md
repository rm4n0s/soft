# Glutter issues

What Soft works around in Glutter (CLAUDE.md "Glutter"), so that it can be fixed in Glutter later.
Each workaround is marked in the code with a `// Glutter:` comment.

## A golden of one window while others are open

- **Broken**: `gluttertest.Tester.MatchesGolden` (and `Screenshot`) render the last scene that was
  composited, of any view; each frame draws every view, the windows of the `WindowRegistry` after
  the implicit view, so while a window of a `WindowManager` is open a golden never shows the main
  window. `Tester.ViewScenes` has the scenes of one view, but the renderer and the golden check
  that would turn one into a golden are in Glutter's internal packages.
- **Workaround**: `internal/gui/gui_test.go` (`mainGolden`): the report windows are destroyed, as
  their user would close them, before the golden of the main window, and the test checks through
  `ViewScenes` that the main window drew last.
- **Fix in Glutter**: `MatchesGolden` and `Screenshot` render the implicit view's last scene, and a
  `MatchesViewGolden(view ui.ViewID, name string)` (with `ScreenshotView`) compares another window.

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
