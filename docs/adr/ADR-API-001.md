# ADR-API-001 — API backward compatibility and versioning (V40-53)

Status: accepted (v4.0).

1. Existing routes keep their paths, methods and response envelopes; new
   capabilities are additive fields or additive routes.
2. body-token endpoints retain their token field for legacy clients but fall
   back to the HttpOnly cookie; no credential is returned in a JSON body.
3. New routes return a structured `{ok,error}` object on failure; a 404 from
   the router always means "unknown endpoint", never a missing resource.
4. Deprecated fields are documented before removal; no field is removed in
   v4.0. `ParsePGN`/`ExportPGN` signatures remain unchanged.
