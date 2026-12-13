# ADR 0003: Shamir threshold sharing over GF(256)

Status: accepted (v3.0.0)

## Decision

An optional mode splits the 32-byte AES key into N shares with
threshold M over GF(256) using the AES polynomial. Each share link
carries one 33-byte share in its fragment (`#s.`). Any M distinct
shares interpolate the key at x = 0; fewer shares reveal nothing.

## Consequences

- Go and JavaScript implementations must agree byte for byte; a
  fixed-PRNG cross vector test guards the format.
- `max_reads` is set to N so each share link can be opened once.
- Passphrase wrap and Shamir mode are mutually exclusive.
