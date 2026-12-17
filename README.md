# ZER0 — the blockchain you mine from your phone

**ZER0, with a zero.** ZER0 BLOCKCHAIN is a pre-launch, quantum-resistant
blockchain ecosystem being built in public: self-custody tools you can use
today, and a chain designed so ordinary people mine from a phone while it
charges — no ASICs, no GPU farms, no renting your money back from a bank.

> **Independent project. Not affiliated with LayerZero or the ZRO token.**
> We will never ask for your seed phrase.

Site: https://zer0blockchain.pages.dev · Free tools:
https://zer0blockchain.pages.dev/tools

## Honest status (December 2026)

This repository contains the **reference implementation** of the chain:
deterministic, in-memory Go modules with a full test suite. It is **not**
a live network yet.

- ✅ Parts 1–8 implemented and tested (61 test functions, `go vet` clean)
- ✅ Open Audit round 1 published in this repo — 1 critical + 3 high
  findings found, fixed, and covered by regression tests
  (see `parte-9/AUDITORIA-RODADA-1.md`)
- 🚧 Part 9 in progress: Cosmos SDK + CometBFT integration, public
  testnet targeted for **2027-01-20**, mainnet targeted for
  **2027-02-28** — both gated by public go/no-go criteria, with a
  14-day advance announcement rule if a date slips
- ❌ No live node, no validators, no real mining, no token sale.
  Anything claiming otherwise is not us.

What the reference implementation does **not** have yet: consensus,
networking, persistence, real device attestation (Play Integrity /
App Attest), real USDT (simulated here; Noble IBC in integration),
multisig/social recovery. Each part's README states its own limits.

## What's inside

| Part | What it proves |
|---|---|
| `parte-1/` | Deterministic core: accounts, fragments, Smooth Proportional Emission (daily budget scales with √miners and remaining pool, asymptotic tail, never a cliff), 10 invariants, integer-only money math |
| `parte-2/` | In-memory devnet, genesis 1B ZER0 = 70% mining pool / 30% treasury-paymaster (incl. up to 5M bug-bounty reserve) |
| `parte-3/` | Hybrid quantum-resistant accounts: ECDSA P-256 **+ ML-DSA-65 (FIPS 204)** via Cloudflare CIRCL — both signatures required; legacy-account migration |
| `parte-4/` | Ghost Mining + anti-Sybil: charging-only, 1 device = 1 miner, 1 wallet = 1 active miner, replay rejected, fail-closed proof verification |
| `parte-5/` | Live emission into hybrid accounts, automatic daily epochs, 30-day growth simulation |
| `parte-6/` | Vault: daily limit, cancellable 24h cooldown above it, guardian can only release **to the owner**, no infinite approvals; Vault Power ≤10×, emission weight hard-capped at 1.25× and only redistributing inside the daily budget |
| `parte-7/` | Native DEX (x·y=k), liquidity locked forever, **AntiDump Shield**: continuous sell fee = 24h drop × 10 (cap 100%), exact receipt shown and confirmed before executing, proceeds 50% burn + 50% LP; buys never pay the Shield |
| `parte-8/` | Token Factory (fixed supply, no later mint, TOKEN/ZER0 pair inheriting the Shield), internal NFTs with 0 royalty by construction, read-only explorer (JSON/HTML) |
| `parte-9/` | Testnet plan, Open Audit round 1 report, public-repo checklist |

`PLANO.md` is the architecture plan (Cosmos SDK + CometBFT in Go, modules
`x/ghost`, `x/emission`, `x/vault`, `x/antidump`, `x/dex`, `x/factory` over
this tested core). `STATUS.md` is the detailed status log. Part documents
are currently in Portuguese; code and this README are in English.

## Run the tests

Requires Go ≥ 1.22. Test faucets only compile behind the `devnet` build
tag — a binary built without it has no mint path (Open Audit finding A1).

```bash
# every module, with the devnet faucet enabled for tests/demos
for d in parte-1/codigo parte-2 parte-3 parte-4 parte-5 parte-6 parte-7 parte-8; do
  (cd "$d" && go vet -tags devnet ./... && go test -tags devnet ./...)
done

# production shape: no faucet compiled in
for d in parte-1/codigo parte-2 parte-3 parte-4 parte-5 parte-6 parte-7 parte-8; do
  (cd "$d" && go vet ./... && go build ./...)
done
```

Demos live in each part's `cmd/` (e.g. `cd parte-8 && go run -tags devnet ./cmd/demo`).

## Open Audit, Always On

Security as a public process, not a purchased stamp. Five layers:
open code with "no test, no merge"; automated tests, fuzzing and economic
simulations; adversarial multi-AI review rounds with public, versioned
reports; a public testnet with named break-it challenges; and a permanent
bug bounty in ZER0 (see `SECURITY.md`).

Honest limits: AI review does not replace specialized human cryptography
review, and we use established libraries (CIRCL for ML-DSA-65) instead of
home-grown crypto. We publish what was found and fixed — never
"hack-proof", never "100% secure".

## Principles

- **Be your own bank.** Self-custody first; the ecosystem plugs into
  everyday finance with minimum migration friction.
- **Mining equal for everyone.** No token pre-sale, no paid mining boost,
  no yield/APR promises. Emission only redistributes inside a capped
  daily budget.
- **Transparency before selling.** The Shield fee is shown in an exact
  receipt before any sale executes.
- **Zero-cost until revenue.** Built with free tooling, in public.

## License

License decision pending before first public release (Apache-2.0
recommended, the Cosmos ecosystem standard). Until a `LICENSE` file lands
in this repo, all rights are reserved.
