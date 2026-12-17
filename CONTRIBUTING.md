# Contributing to ZER0

Thanks for looking. This chain is built in public, in small testable
parts, under one rule:

## No test, no merge

Every change ships with a test that would have caught the bug or proves
the new behavior. Security fixes ship with a regression test reproducing
the attack (see the C1/A1/A2 fixes from audit round 1).

## Ground rules

- **Integer money math only.** No floats in balances, emission, fees or
  prices. Floats are allowed only inside clearly-marked simulations.
- **No home-grown cryptography.** Use established, audited libraries
  (e.g. Cloudflare CIRCL for ML-DSA-65). New crypto needs specialized
  review before merge.
- **Fail closed.** Defaults must refuse (proof verification, faucets,
  approvals). Test faucets compile only behind the `devnet` build tag.
- **No client-computed values in state transitions.** Recalculate from
  state; receipts are stored server-side and executed by ID, single-use.
- **Supply is sacred.** 1B ZER0 total, 70/30 genesis. Any change that
  could break the invariant needs an invariant test.
- **Honest docs.** If a limit exists, write it in the part's README.
  Never promise yield, price, or launch dates in code or docs.

## Workflow

1. Open an issue describing the change (or pick an open audit finding).
2. Fork, branch, implement with tests.
3. Run the full suite (see README) with and without `-tags devnet`.
4. `gofmt` clean, `go vet` clean.
5. Open a PR linking the issue; explain the invariant your test protects.

Security issues do **not** go in public issues — see `SECURITY.md`.
Never post a seed phrase or private key anywhere.
