# Zero-asset sound specification (V30-34)

All six game sounds are synthesized procedurally with Web Audio; no file is
fetched at runtime and no external runtime dependency is added.

| Kind | Trigger | Synthesis |
|---|---|---|
| move | quiet move | short filtered noise + one resonant body tone |
| capture | capture | 1.35× noise frequency and decay, brighter body |
| check | move giving check | 1.7× pitch and decay |
| castle | castling | 1.15× variant of move, two-tone body |
| end | game over | 0.8× low, soft body |
| tick | low time | single 50 ms oscillator pulse |

Legacy `promote`, `start`, `explode` and `notify` kinds remain available for
backwards compatibility and are synthesized by the same engine. Custom audio
upload is disabled by default; previously stored assets stay readable but are
never fetched for game sounds. (Evidence: `scripts/audio_smoke.js`.)
