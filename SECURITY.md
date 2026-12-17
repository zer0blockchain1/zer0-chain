# Security Policy — ZER0 BLOCKCHAIN

ZER0 is pre-launch. There is no live network and no real money at stake
yet — which is exactly when we want you to break things. Security here is
**Open Audit, Always On**: open code, public reports, permanent bounty.

> We will never ask for your seed phrase, private keys, or password.
> Anyone who does is scamming you — including anyone claiming to be us.

## Reporting a vulnerability

Report privately first, so users are protected while a fix is prepared:

- Open a **private security advisory** on this repository
  (GitHub → Security → Report a vulnerability), or
- Contact the project through the official site:
  https://zer0blockchain.pages.dev

Include: affected part/module and file, a minimal reproduction (a failing
test is perfect), impact, and your suggested severity. Never include a
real seed phrase or private key in a report — use test keys.

**Embargo:** up to **90 days** from report to public disclosure, or until
a fix ships, whichever comes first. Critical issues affecting a live
network get fixed and disclosed faster. After the embargo, the finding,
fix, and reporter credit (if wanted) are published in the audit reports
in this repo.

## Bug bounty (permanent)

Paid in ZER0 from a reserve of up to **5,000,000 ZER0** inside the 30%
treasury allocation, plus future DEX/Shield fee recycling. If the reserve
runs out, the bounty pauses publicly — it is never paid by inflating
supply beyond 1B.

| Severity | Reward (ZER0) | Examples |
|---|---|---|
| Critical | 50,000 – 250,000 | Drain a pool, mint beyond supply, forge a signature/receipt, steal from a Vault |
| High | 10,000 – 50,000 | Bypass anti-Sybil at scale, break emission caps, freeze user funds |
| Medium | 2,000 – 10,000 | Manipulate Shield reference in realistic liquidity, DoS on state growth |
| Low | 200 – 2,000 | Determinism/consistency bugs, misleading explorer output |

Notes, honestly: ZER0 has no market price pre-launch, so bounty value is
whatever the network becomes — we say that plainly instead of promising a
fiat figure. Duplicate or already-known findings (see
`parte-9/AUDITORIA-RODADA-1.md` for open mediums/lows) are credited but
not paid twice. Good-faith research within this scope is welcome; do not
attack other users, infrastructure you don't own, or social-engineer
anyone.

## Scope

**In scope:** everything in this repository — the reference implementation
(Parts 1–8), and later the Cosmos modules, testnet, explorer and faucet
as they land.

**Out of scope:** the marketing site's static content, third-party
services (GitHub, Cloudflare, Gumroad, social networks), findings that
require a victim's seed phrase/device compromise, spam, and theoretical
issues with no executable reproduction.

Known open items from audit round 1 (already documented, work in
progress): real device attestation (A3), mediums M1–M6 and lows B1–B3 in
`parte-9/AUDITORIA-RODADA-1.md`.

## Go / no-go commitments

- **Testnet** only with: green test suite, zero open criticals, audit
  reports published.
- **Mainnet** only after: a public testnet period without criticals
  (target ≥ 21 days), active bounty, and a second adversarial review
  round on frozen code.
- If a criterion fails, the date moves and is announced **14 days ahead**
  — never a silent delay, never a launch over a known critical.

## What we will never claim

"Hack-proof", "100% secure", "audited" as a guarantee. We publish what
was tested, what was found, and what was fixed — and let the record speak.
