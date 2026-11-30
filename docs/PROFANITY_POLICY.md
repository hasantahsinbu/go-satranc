# Profanity normalization and policy (V40-26)

Input is lowercased with Turkish folding (ı→i, ş→s, ğ→g, ü/u→u, ö/o→o,
ç/c→c), confusable digits and Cyrillic lookalikes are mapped to Latin, and
separator insertions are collapsed before matching. Only the normalized form
is compared; the raw message is never logged.

Policy (default): threshold `mask`, maximum 500 characters, six seeded terms.
Masking replaces only the matched token; `block` is used for oversized or
empty messages. No external service or model is consulted. The engine is a
deterministic pure function so fuzz targets can assert bounded output.
