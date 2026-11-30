# ADR-AUTH-001 — Session credential delivery

Status: accepted (v3.0).

The session token is delivered only through an HttpOnly, SameSite=Lax cookie. Register/login JSON bodies never contain it. Endpoints that historically accepted a body token fall back to the cookie via requestToken. This closes V30-F-02 and unblocks the social/challenge lane.
