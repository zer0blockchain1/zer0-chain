package factory

import (
	"encoding/json"
	"strings"
	"testing"

	zerocore "zer0core"
	"zer0emission/emission"
)

const Z = zerocore.Uzer0PerZer0
const T = UnitsPerToken

// setup: creator with 200,000 ZER0 creates CAFE, fixed supply
// 1,000,000 tokens, pool 950,000 CAFE / 95,000 ZER0 (price 0.10
// ZER0 per CAFE). Creator keeps 50,000 CAFE. Selling 50,000 CAFE
// executes at 0.095 = drop 5% = Shield 50%.
func setup(t *testing.T) (*Chain, *emission.Miner) {
	t.Helper()
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	creator, err := c.Dex.Vault.Emission.AddMiner("creator-phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Dex.Vault.Emission.Hybrid.FundForTest(creator.Address, 200_000*Z); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateToken(creator, "CAFE", "Cafe Token", 1_000_000*T, 950_000*T, 95_000*Z); err != nil {
		t.Fatal(err)
	}
	if !c.CheckSupply() {
		t.Fatal("supply ZER0 quebrado no setup")
	}
	return c, creator
}

func TestCreateTokenFixedSupply(t *testing.T) {
	c, creator := setup(t)
	tok, err := c.Token("CAFE")
	if err != nil {
		t.Fatal(err)
	}
	if tok.SupplyUnits != 1_000_000*T || tok.CirculatingUnits() != 1_000_000*T {
		t.Fatalf("supply=%d circ=%d", tok.SupplyUnits, tok.CirculatingUnits())
	}
	if got := c.TokenBalance("CAFE", creator.Address); got != 50_000*T {
		t.Fatalf("creator balance=%d, esperado %d", got, 50_000*T)
	}
	if err := c.MintToken(creator, "CAFE", 1*T); err != ErrFixedSupply {
		t.Fatalf("mint extra: err=%v, esperado ErrFixedSupply", err)
	}
	if _, err := c.CreateToken(creator, "CAFE", "dup", 10*T, 5*T, 1*Z); err != ErrSymbolTaken {
		t.Fatalf("simbolo duplicado: err=%v", err)
	}
	if _, err := c.CreateToken(creator, "ZER0", "fake", 10*T, 5*T, 1*Z); err != ErrBadSymbol {
		t.Fatalf("simbolo reservado: err=%v", err)
	}
	if err := c.RemoveLiquidityToken(creator, "CAFE", 1); err != ErrLiquidityLocked {
		t.Fatalf("remover liquidez: err=%v", err)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("CAFE supply fixo %d units, creator %d, pool %d/%d, mint recusado", tok.SupplyUnits, c.TokenBalance("CAFE", creator.Address), tok.ReserveToken, tok.ReserveZer0)
}

func TestNormalTradeNoShield(t *testing.T) {
	c, _ := setup(t)
	buyer, err := c.Dex.Vault.Emission.AddMiner("buyer-phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Dex.Vault.Emission.Hybrid.FundForTest(buyer.Address, 10_000*Z); err != nil {
		t.Fatal(err)
	}
	// Buy 1,000 ZER0 worth of CAFE: no shield on buys.
	q, err := c.QuoteBuyToken(buyer, "CAFE", 1_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteBuyToken(buyer, "CAFE", q.ID); err != nil {
		t.Fatal(err)
	}
	if got := c.TokenBalance("CAFE", buyer.Address); got != q.TokenOutUnits || got <= 0 {
		t.Fatalf("buyer CAFE=%d quote=%d", got, q.TokenOutUnits)
	}
	// Small sell back: drop < 1%, shield 0.
	r, err := c.QuoteSellToken(buyer, "CAFE", 100*T)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShieldFeeUnits != 0 {
		t.Fatalf("venda normal pagou shield: drop=%dbps fee=%d", r.DropBps, r.ShieldFeeUnits)
	}
	before, _ := c.Dex.Vault.Emission.Balance(buyer.Address)
	done, err := c.ExecuteSellToken(buyer, "CAFE", r.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := c.Dex.Vault.Emission.Balance(buyer.Address)
	if after-before != done.Zer0OutUzer0 {
		t.Fatalf("zer0 recebido=%d recibo=%d", after-before, done.Zer0OutUzer0)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("buy 1000 ZER0 -> %d units CAFE; sell 100 CAFE -> %d uzer0, shield 0", q.TokenOutUnits, done.Zer0OutUzer0)
}

func TestDumpShieldInherited(t *testing.T) {
	c, creator := setup(t)
	r, err := c.QuoteSellToken(creator, "CAFE", 50_000*T)
	if err != nil {
		t.Fatal(err)
	}
	if r.DropBps != 500 || r.ShieldFeeBps != 5_000 {
		t.Fatalf("drop=%dbps shield=%dbps, esperado 500/5000", r.DropBps, r.ShieldFeeBps)
	}
	if r.ShieldFeeUnits != 25_000*T || r.BurnUnits != 12_500*T || r.ToLPUnits != 12_500*T {
		t.Fatalf("shield=%d burn=%d lp=%d", r.ShieldFeeUnits, r.BurnUnits, r.ToLPUnits)
	}
	if _, err := c.ExecuteSellToken(creator, "CAFE", r.ID, false); err != ErrConfirmShield {
		t.Fatalf("sem confirmacao: err=%v", err)
	}
	before, _ := c.Dex.Vault.Emission.Balance(creator.Address)
	done, err := c.ExecuteSellToken(creator, "CAFE", r.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := c.Dex.Vault.Emission.Balance(creator.Address)
	if after-before != done.Zer0OutUzer0 {
		t.Fatalf("executado difere do recibo: %d vs %d", after-before, done.Zer0OutUzer0)
	}
	tok, _ := c.Token("CAFE")
	if tok.BurnedUnits != 12_500*T || tok.CirculatingUnits() != 1_000_000*T-12_500*T {
		t.Fatalf("burn=%d circ=%d", tok.BurnedUnits, tok.CirculatingUnits())
	}
	if tok.SupplyUnits != 1_000_000*T {
		t.Fatal("supply fixo mudou")
	}
	if !c.CheckSupply() {
		t.Fatal("supply ZER0 quebrado")
	}
	t.Logf("dump 50k CAFE: shield 50%% burn %d units, zer0Out %d uzer0, circ %d", tok.BurnedUnits, done.Zer0OutUzer0, tok.CirculatingUnits())
}

func TestNFTCollectionMintTransfer(t *testing.T) {
	c, creator := setup(t)
	other, err := c.Dex.Vault.Emission.AddMiner("collector-phone")
	if err != nil {
		t.Fatal(err)
	}
	col, err := c.CreateCollection(creator, "ARTE", "Arte ZER0", 2)
	if err != nil {
		t.Fatal(err)
	}
	if col.RoyaltyBps != 0 {
		t.Fatalf("royalty=%d, esperado 0", col.RoyaltyBps)
	}
	n1, err := c.MintNFT(creator, "ARTE", creator.Address, "ipfs://arte/1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.MintNFT(other, "ARTE", other.Address, "ipfs://fake"); err != ErrNotOwner {
		t.Fatalf("mint por nao-criador: err=%v", err)
	}
	if err := c.TransferNFT(other, "ARTE", n1.ID, other.Address); err != ErrNotOwner {
		t.Fatalf("transfer por nao-dono: err=%v", err)
	}
	if err := c.TransferNFT(creator, "ARTE", n1.ID, other.Address); err != nil {
		t.Fatal(err)
	}
	if owner, ok := c.NFTOwner("ARTE", 1); !ok || owner != other.Address {
		t.Fatalf("owner=%s ok=%v", owner, ok)
	}
	if _, err := c.MintNFT(creator, "ARTE", creator.Address, "ipfs://arte/2"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MintNFT(creator, "ARTE", creator.Address, "ipfs://arte/3"); err != ErrMaxSupply {
		t.Fatalf("acima do max supply: err=%v", err)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("ARTE#1 transferido para %s, royalty 0, max supply 2 respeitado", other.Address)
}

func TestExplorerReflectsRealState(t *testing.T) {
	c, creator := setup(t)
	// Mine one day so emission/pool move for real.
	if err := c.Dex.Vault.Emission.Mine(creator, 8); err != nil {
		t.Fatal(err)
	}
	if err := c.Advance(86_400); err != nil {
		t.Fatal(err)
	}
	// Dump to create token burn, mint+transfer an NFT.
	r, err := c.QuoteSellToken(creator, "CAFE", 50_000*T)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteSellToken(creator, "CAFE", r.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateCollection(creator, "ARTE", "Arte ZER0", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MintNFT(creator, "ARTE", creator.Address, "ipfs://arte/1"); err != nil {
		t.Fatal(err)
	}

	snap := c.Explorer()
	if !snap.SupplyInvariantOK || snap.SupplyTotalUzer0 != zerocore.SupplyTotal {
		t.Fatal("explorer: supply nao integro")
	}
	if snap.Epoch != 1 || snap.MiningPoolUzer0 >= zerocore.PoolGenesis {
		t.Fatalf("explorer: epoch=%d pool=%d (emissao nao refletiu)", snap.Epoch, snap.MiningPoolUzer0)
	}
	if len(snap.Tokens) != 1 || snap.Tokens[0].BurnedUnits != 12_500*T || !snap.Tokens[0].LiquidityLocked {
		t.Fatalf("explorer tokens: %+v", snap.Tokens)
	}
	if len(snap.NFTs) != 1 || snap.NFTs[0].Owner != creator.Address {
		t.Fatalf("explorer nfts: %+v", snap.NFTs)
	}
	found := false
	for _, a := range snap.Accounts {
		if a.Address == creator.Address && len(a.NFTs) == 1 && a.NFTs[0] == "ARTE#1" {
			found = true
		}
	}
	if !found {
		t.Fatal("explorer: conta do criador sem ARTE#1")
	}
	if len(snap.FactoryTxs) < 4 || len(snap.Blocks) == 0 {
		t.Fatalf("explorer txs=%d blocks=%d", len(snap.FactoryTxs), len(snap.Blocks))
	}
	raw, err := c.ExplorerJSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded Snapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Tokens[0].Symbol != "CAFE" || decoded.BurnedUzer0 != snap.BurnedUzer0 {
		t.Fatal("JSON do explorer diverge do estado")
	}
	htmlOut := c.ExplorerHTML()
	for _, want := range []string{"ZER0 Explorer", "CAFE", "ARTE#1", "locked forever"} {
		if !strings.Contains(htmlOut, want) {
			t.Fatalf("HTML sem %q", want)
		}
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
	t.Logf("explorer: epoch %d pool %d uzer0, CAFE burn %d units, %d factory txs, %d blocks, JSON %d bytes",
		snap.Epoch, snap.MiningPoolUzer0, snap.Tokens[0].BurnedUnits, len(snap.FactoryTxs), len(snap.Blocks), len(raw))
}

// Audit round 1, C1 regression (Factory): tampering the receipt
// copy to drain the token pool buys nothing; execution is by ID
// from state, single use, owner only.
func TestBuyTokenReceiptTamperAttackFails(t *testing.T) {
	c, _ := setup(t)
	buyer, err := c.Dex.Vault.Emission.AddMiner("attacker-phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Dex.Vault.Emission.Hybrid.FundForTest(buyer.Address, 10_000*Z); err != nil {
		t.Fatal(err)
	}
	q, err := c.QuoteBuyToken(buyer, "CAFE", 1_000*Z)
	if err != nil {
		t.Fatal(err)
	}
	forged := q
	forged.TokenOutUnits = 900_000 * T // C1 attack payload
	forged.Zer0InUzer0 = 1
	_ = forged // no API accepts caller values anymore; ID only

	other, err := c.Dex.Vault.Emission.AddMiner("other-phone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteBuyToken(other, "CAFE", q.ID); err != ErrNotOwner {
		t.Fatalf("outro comprador executou: err=%v", err)
	}
	if _, err := c.ExecuteBuyToken(buyer, "CAFE", 999_999); err != ErrNoReceipt {
		t.Fatalf("ID inexistente executou: err=%v", err)
	}
	done, err := c.ExecuteBuyToken(buyer, "CAFE", q.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.TokenBalance("CAFE", buyer.Address); got != q.TokenOutUnits || done.TokenOutUnits != q.TokenOutUnits {
		t.Fatalf("executado %d, cotado %d: adulteracao vazou", got, q.TokenOutUnits)
	}
	if _, err := c.ExecuteBuyToken(buyer, "CAFE", q.ID); err != ErrNoReceipt {
		t.Fatalf("reuso de recibo executou: err=%v", err)
	}
	tok, _ := c.Token("CAFE")
	if tok.ReserveToken < 900_000*T {
		t.Fatalf("pool drenada: reserva %d", tok.ReserveToken)
	}
	if !c.CheckSupply() {
		t.Fatal("supply quebrado")
	}
}
