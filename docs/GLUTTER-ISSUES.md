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
