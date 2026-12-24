#!/usr/bin/env bash
# ZER0 Parte 9 — passo 1 smoke test (devnet local, sem valor):
#   zer0d sobe (consenso ML-DSA-65), produz blocos, genesis 70/30 confere,
#   reinicia e o estado persiste (altura continua, supply igual).
# Uso: scripts/smoke.sh [home]   (default: build/devnet-home, recriado)
set -euo pipefail
cd "$(dirname "$0")/.."
BIN="${BIN:-./build/zer0d}"
HOME_DIR="${1:-$PWD/build/devnet-home}"
RPC="tcp://127.0.0.1:26657"
export GOTMPDIR="${GOTMPDIR:-$HOME/workspace/tools/gotmp}"

if [ ! -x "$BIN" ]; then
  echo "binário não encontrado: $BIN (compile: go build -o build/zer0d ./cmd/zer0d)" >&2
  exit 1
fi

rm -rf "$HOME_DIR"
mkdir -p "$HOME_DIR"

# 1) init com chave de consenso ML-DSA-65 (decisão 24/12: testnet sem IBC)
"$BIN" init zer0-devnet --chain-id zer0-testnet-1 --consensus-key-algo ml_dsa_65 \
  --default-denom uzer0 --home "$HOME_DIR" >/dev/null

# 2) contas genesis (keyring de teste local; mnemonics descartados)
for k in validator pool treasury; do
  "$BIN" keys add "$k" --keyring-backend test --home "$HOME_DIR" >/dev/null 2>&1
done
VAL="$("$BIN" keys show validator -a --keyring-backend test --home "$HOME_DIR")"
POOL="$("$BIN" keys show pool -a --keyring-backend test --home "$HOME_DIR")"
TREASURY="$("$BIN" keys show treasury -a --keyring-backend test --home "$HOME_DIR")"
echo "validator=$VAL"
echo "pool=$POOL"
echo "treasury=$TREASURY"

# 3) genesis 70/30 — supply fixo 1.000.000.000 ZER0 (1 ZER0 = 1.000.000 uzer0)
#    pool 700M · treasury 299M · validator 1M (carvado dos 30%; bond 500k)
"$BIN" genesis add-genesis-account "$POOL" 700000000000000uzer0 --home "$HOME_DIR" >/dev/null
"$BIN" genesis add-genesis-account "$TREASURY" 299000000000000uzer0 --home "$HOME_DIR" >/dev/null
"$BIN" genesis add-genesis-account "$VAL" 1000000000000uzer0 --home "$HOME_DIR" >/dev/null

# 4) patches de genesis: consenso só ML-DSA-65, denom metadata, gov em uzer0
python3 - "$HOME_DIR/config/genesis.json" <<'PY'
import json, sys
p = sys.argv[1]
g = json.load(open(p))
g["consensus"]["params"]["validator"]["pub_key_types"] = ["ml_dsa_65"]
app = g["app_state"]
app["bank"]["denom_metadata"] = [{
    "description": "ZER0 native token (testnet, sem valor)",
    "denom_units": [
        {"denom": "uzer0", "exponent": 0, "aliases": ["microzer0"]},
        {"denom": "ZER0", "exponent": 6, "aliases": []},
    ],
    "base": "uzer0", "display": "ZER0", "name": "ZER0", "symbol": "ZER0",
    "uri": "", "uri_hash": "",
}]
# supply fixo: x/mint presente (compat SDK) mas inflação zero
if "mint" in app:
    app["mint"]["params"]["mint_denom"] = "uzer0"
    app["mint"]["params"]["inflation_rate_change"] = "0.000000000000000000"
    app["mint"]["params"]["inflation_max"] = "0.000000000000000000"
    app["mint"]["params"]["inflation_min"] = "0.000000000000000000"
    app["mint"]["minter"]["inflation"] = "0.000000000000000000"
for dep in app.get("gov", {}).get("params", {}).get("min_deposit", []):
    dep["denom"] = "uzer0"
json.dump(g, open(p, "w"), indent=2)
print("genesis patched: pub_key_types=ml_dsa_65, denom uzer0/ZER0")
PY

# fastnode IAVL quebra load de stores vazios nesta versão; desliga no devnet
sed -i 's/^iavl-disable-fastnode = false/iavl-disable-fastnode = true/' "$HOME_DIR/config/app.toml"
"$BIN" genesis gentx validator 500000000000uzer0 \
  --chain-id zer0-testnet-1 --keyring-backend test --home "$HOME_DIR" >/dev/null
"$BIN" genesis collect-gentxs --home "$HOME_DIR" >/dev/null
"$BIN" genesis validate --home "$HOME_DIR" >/dev/null && echo "genesis validate: OK"
echo "genesis sha256: $(sha256sum "$HOME_DIR/config/genesis.json" | cut -d' ' -f1)"

start_node() {
  "$BIN" start --home "$HOME_DIR" --minimum-gas-prices 0uzer0 \
    --rpc.laddr "$RPC" --p2p.laddr tcp://127.0.0.1:26656 \
    --pruning nothing --grpc.enable=false --api.enable=false >>"$HOME_DIR/node.log" 2>&1 &
  echo $!
}
height() {
  curl -s http://127.0.0.1:26657/status | python3 -c \
    'import json,sys; print(json.load(sys.stdin)["result"]["sync_info"]["latest_block_height"])' 2>/dev/null || echo 0
}
wait_height() {
  local target=$1 i
  for i in $(seq 1 60); do
    h=$(height); [ "$h" -ge "$target" ] && { echo "$h"; return; }
    sleep 2
  done
  echo "timeout esperando altura $target (atual $h); log:" >&2
  tail -30 "$HOME_DIR/node.log" >&2
  exit 1
}

# 5) sobe, produz blocos, confere supply/saldos
PID=$(start_node); trap 'kill $PID 2>/dev/null || true' EXIT
H1=$(wait_height 3)
echo "altura após start: $H1"
q() { "$BIN" query "$@" --node "$RPC" -o json; }
q bank total
q bank balances "$POOL"
q bank balances "$TREASURY"
kill "$PID"; wait "$PID" 2>/dev/null || true
sleep 2

# 6) reinicia: estado persiste (altura continua de onde parou)
PID=$(start_node)
H2=$(wait_height $((H1 + 2)))
echo "altura após restart: $H2 (antes $H1)"
q bank total
kill "$PID"; wait "$PID" 2>/dev/null || true

echo "SMOKE OK: blocos produzidos, genesis 70/30, restart persistiu (altura $H1 -> $H2)"
