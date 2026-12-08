# v4.0 accessibility and mobile checklist (V40-40/41/48)

Static checks (executed):

- all new controls carry `aria-label` or visible Turkish text;
- coach, studio, article, chat and rematch panels use `aria-live` for status;
- every new button is a native `<button>` with `type="button"` and is
  keyboard reachable via Tab/Enter/Escape;
- `prefers-reduced-motion` disables transitions; touch targets are >=44 px;
- safe-area insets are respected on small screens.

UNVERIFIED (device required, exact steps recorded):

1. Open `/settings` in Android Chrome on a 360x740 viewport; toggle board
   colours and keyboard entry; verify no horizontal scroll and 44 px targets.
2. On the same device, open `/studio`, paste a PGN, add an arrow and download
   a PNG; verify the file opens in the gallery.
3. Connect a Bluetooth keyboard; use `Af3`, `g1f3` and Escape in the move
   entry; verify the live region announces the result.

These steps were not run in this environment (no browser/device available), so
they are NOT marked CONFIRMED.

## Phase 10 pages

- `/variant-maker`: dimension selects and palette buttons have names; board
  squares are buttons with arrow-key navigation across the actual width.
- `/scanner`: upload/camera controls are labelled; confidence is not conveyed by
  colour alone (low-confidence cells get a warning and manual picker); camera
  tracks stop on hide/pagehide/unload.
- `/lan`: peer cards use textContent, action buttons have names, and manual
  address errors are announced with `role=status`.
- `/leagues`, `/puzzles` quests, `/puzzle-studio`, `/report`: headings, progress
  elements, print CSS and focus-visible outlines; no horizontal overflow at
  390x844. The editor palette now sets `aria-label` alongside its title.
