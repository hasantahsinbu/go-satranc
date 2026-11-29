# ADR-TOURNEY-001 — Swiss tournament format

- Status: Accepted (V21-68)
- Context: `arena` (continuous pairing) and `round_robin` (circle method) are
  the only formats. A fixed-length event with many players needs a format that
  pairs similar scores without requiring every pairwise meeting.
- Decision: Add `swiss` as a server-validated format. Pairings are computed
  from the standings: sort by score descending, games played ascending and ID
  ascending; pair the top unplayed opponent with preference for close scores
  and balanced colours; award a one-point bye to the lowest unpaired player
  when the field is odd. Pairings are deterministic for a given snapshot.
- Tiebreaks: Sonneborn–Berger (sum of defeated opponents' scores plus half the
  drawn opponents' scores) and Buchholz (sum of all opponents' scores) are
  computed from recorded results, never invented. A crosstable exposes the
  result of every completed pairing from each player's perspective.
- Consequences: `Format` is validated server-side; unknown values fall back to
  `arena`. Snapshot/restart recovery of Swiss rounds is covered by V21-69. No
  new dependency is introduced.
