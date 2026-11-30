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
