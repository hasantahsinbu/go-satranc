# Second-look inspection and prioritized upgrades (V40-41)

Evidence re-checked against HEAD; findings are estimates, not measurements
unless backed by the recorded gates.

1. **High — shared-mutex fan-out in RoomManager.Broadcast.** `Broadcast`
   re-locks each room after reading IDs. Consolidating the ID read and
   snapshot into one critical section removes the interleaving window noted
   in `docs/RACE_AUDIT.md`. No runtime `-race` log exists locally; CI owns it.
2. **High — chat token lifetime.** `SessionManager.Issue` reads the revocation
   epoch before taking its mutex. Moving that read into the critical section
   removes a static race with `RevokeAll`.
3. **Medium — unbounded IDB fallback maps.** The `dbFallback` maps in
   `web/shared.js` never evict; a bounded LRU matching the server's storage
   caps prevents long-session memory growth.
4. **Medium — legacy English UI literals.** Several HTML pages still ship
   English labels; the Turkish-string gate now covers all new surfaces and
   should be extended page by page.
5. **Low — dead JS chains.** `refreshLobby`, `runAnalysis` and duplicate
   analysis declarations remain; removal is safe only after the static DOM
   audit proves the allowlist is unchanged.
