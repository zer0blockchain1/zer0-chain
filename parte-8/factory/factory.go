// Package factory is ZER0 Part 8: Token/NFT Factory + explorer,
// integrated with Parts 1-7 (core, devnet, hybrid accounts, Ghost,
// live emission, Vault, DEX + AntiDump Shield).
//
// Rules implemented (plan Part 8 + master dossier):
//
//   - Token creation with FIXED supply defined at creation. There
//     is no mint path afterwards: MintToken always fails. The
//     whole supply is issued once, to the creator, minus the
//     token side of the initial liquidity.
//   - Every token gets the default pair TOKEN/ZER0 on the native
//     DEX curve (x*y=k), inheriting the AntiDump Shield exactly
//     as Part 7: continuous, drop < 1% fee 0, drop >= 1% fee =
//     drop x 10 capped at 100%, ATH Ratchet reference, exact
//     receipt before selling, explicit confirmation when the
//     shield fee is non-zero, proceeds 50% burn (of the token)
//   - 50% LP. Liquidity locked forever, no removal path.
//   - Internal NFTs: collections with max supply, sequential
//     mint by the collection creator, transfer by owner only,
//     royalty fixed at 0 bps by construction (no hidden
//     royalties: there is no field to set one).
//   - Explorer: read-only snapshot of real state (blocks, txs,
//     accounts, pools, emission of the day, total burn, tokens,
//     NFTs) as JSON and as a simple HTML report. It reads the
//     same state the chain executes on; nothing is estimated.
//
// ZER0 supply accounting: each token pool's ZER0 reserve lives in
// a dedicated core account, so the Part 1 invariant (accounts +
// mining pool + treasury == 1B) keeps holding.
package factory

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math/big"
	"sort"
	"strings"

	zerocore "zer0core"
	"zer0dex/dex"
	"zer0emission/emission"
)

const (
	UnitsPerToken int64 = 1_000_000 // token base units, 6 decimals

	BaseFeeBps     = dex.BaseFeeBps
	ShieldStartBps = dex.ShieldStartBps
	ShieldMult     = dex.ShieldMult
	ShieldCapBps   = dex.ShieldCapBps
	BurnShareBps   = dex.BurnShareBps

	priceScale int64 = 1_000_000 // uZER0 per token x 1e6
)

var (
	ErrBadAmount       = errors.New("valor deve ser positivo")
	ErrInsufficient    = errors.New("saldo insuficiente")
	ErrSymbolTaken     = errors.New("simbolo ja existe")
	ErrBadSymbol       = errors.New("simbolo invalido (2-10 letras maiusculas/numeros, nao ZER0/USDT)")
	ErrTokenNotFound   = errors.New("token nao encontrado")
	ErrFixedSupply     = errors.New("supply fixo definido na criacao: mint posterior impossivel")
	ErrNoLiquidity     = errors.New("pool sem liquidez")
	ErrLiquidityLocked = errors.New("liquidez travada para sempre: remocao impossivel")
	ErrNoReceipt       = errors.New("recibo nao encontrado; faca uma cotacao antes")
	ErrStaleReceipt    = errors.New("pool mudou desde o recibo; faca um novo QuoteSellToken")
	ErrConfirmShield   = errors.New("taxa do Shield exige confirmacao explicita do recibo")
	ErrNotOwner        = errors.New("operacao exige as chaves do dono")
	ErrAccountNotFound = errors.New("conta nao encontrada")
	ErrCollectionTaken = errors.New("colecao ja existe")
	ErrCollectionNF    = errors.New("colecao nao encontrada")
	ErrMaxSupply       = errors.New("colecao esgotada: max supply atingido")
	ErrNFTNotFound     = errors.New("nft nao encontrado")
)

type observation struct {
	at    int64
	price int64 // scaled uZER0 per token
}

// Token is a fixed-supply factory token with its TOKEN/ZER0 pool.
type Token struct {
	Symbol       string
	Name         string
	Creator      string
	SupplyUnits  int64 // fixed at creation, never changes
	BurnedUnits  int64 // shield burn; circulating = supply - burned
	PoolAddress  string
	ReserveToken int64 // base units in pool
	ReserveZer0  int64 // uzer0 in pool (mirrors PoolAddress liquid)
	TotalShares  int64

	balances    map[string]int64
	shares      map[string]int64
	obs         []observation
	receipts    map[uint64]SellReceipt
	buyReceipts map[uint64]BuyReceipt
	version     uint64
}

// CirculatingUnits is supply minus shield-burned.
func (t *Token) CirculatingUnits() int64 { return t.SupplyUnits - t.BurnedUnits }

// SellReceipt is the exact pre-sell quote for TOKEN -> ZER0.
type SellReceipt struct {
	ID              uint64
	Symbol          string
	Seller          string
	AmountInUnits   int64
	DropBps         int64
	ShieldFeeBps    int64
	ShieldFeeUnits  int64
	BurnUnits       int64
	ToLPUnits       int64
	BaseFeeBps      int64
	BaseFeeUnits    int64
	NetInUnits      int64
	Zer0OutUzer0    int64
	RefPriceScaled  int64
	ExecPriceScaled int64
	version         uint64
}

// BuyReceipt is the exact pre-buy quote for ZER0 -> TOKEN (no shield).
// Audit C1: stored in state at quote time and executed ONLY by ID,
// exactly like sell receipts. No caller-supplied value is accepted.
type BuyReceipt struct {
	ID            uint64
	Symbol        string
	Buyer         string
	Zer0InUzer0   int64
	BaseFeeBps    int64
	BaseFeeUzer0  int64
	NetInUzer0    int64
	TokenOutUnits int64
	version       uint64
}

// Collection is an internal NFT collection. RoyaltyBps is always
// 0: there is no way to set a royalty, hidden or otherwise.
type Collection struct {
	Symbol     string
	Name       string
	Creator    string
	MaxSupply  int64
	Minted     int64
	RoyaltyBps int64 // always 0 by construction
}

// NFT is one minted item. MetadataURI is public, on the record.
type NFT struct {
	Collection  string
	ID          int64
	Owner       string
	MetadataURI string
}

// TxRecord is one factory operation in the public log (explorer).
type TxRecord struct {
	Height int64  `json:"height"`
	Kind   string `json:"kind"`
	Actor  string `json:"actor"`
	Detail string `json:"detail"`
	At     int64  `json:"at"`
}

// Chain wraps the Part 7 DEX chain with factory + explorer.
type Chain struct {
	Dex *dex.Chain

	tokens      map[string]*Token
	collections map[string]*Collection
	nfts        map[string]*NFT // "SYMBOL#id"
	txs         []TxRecord
	height      int64
	nextID      uint64
}

func New() (*Chain, error) {
	d, err := dex.New()
	if err != nil {
		return nil, err
	}
	return &Chain{
		Dex:         d,
		tokens:      map[string]*Token{},
		collections: map[string]*Collection{},
		nfts:        map[string]*NFT{},
	}, nil
}

func (c *Chain) core() *zerocore.Core {
	return c.Dex.Vault.Emission.Hybrid.Dev.Core
}

func (c *Chain) Now() int64        { return c.Dex.Now() }
func (c *Chain) CheckSupply() bool { return c.Dex.CheckSupply() }

// Advance moves the shared clock (closing emission epochs, Part 5).
func (c *Chain) Advance(seconds int64) error { return c.Dex.Advance(seconds) }

func (c *Chain) log(kind, actor, detail string) {
	c.height++
	c.txs = append(c.txs, TxRecord{Height: c.height, Kind: kind, Actor: actor, Detail: detail, At: c.Now()})
}

func validSymbol(s string) bool {
	if len(s) < 2 || len(s) > 10 || s == "ZER0" || s == "USDT" {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func (c *Chain) account(addr string) (*zerocore.Account, error) {
	acc, ok := c.core().Accounts[addr]
	if !ok {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

// CreateToken issues a fixed-supply token and opens its default
// TOKEN/ZER0 pool with locked liquidity. supplyUnits is the total
// supply in base units, defined once here and never again.
// liquidityTokenUnits of the supply and liquidityZer0Uzer0 of the
// creator's ZER0 seed the pool, locked forever.
func (c *Chain) CreateToken(creator *emission.Miner, symbol, name string, supplyUnits, liquidityTokenUnits, liquidityZer0Uzer0 int64) (*Token, error) {
	if !validSymbol(symbol) {
		return nil, ErrBadSymbol
	}
	if _, ok := c.tokens[symbol]; ok {
		return nil, ErrSymbolTaken
	}
	if supplyUnits <= 0 || liquidityTokenUnits <= 0 || liquidityTokenUnits >= supplyUnits || liquidityZer0Uzer0 <= 0 {
		return nil, ErrBadAmount
	}
	acc, err := c.account(creator.Address)
	if err != nil {
		return nil, err
	}
	if acc.LiquidUzer0 < liquidityZer0Uzer0 {
		return nil, ErrInsufficient
	}
	poolAddr := "zer0factorypool" + strings.ToLower(symbol)
	if err := c.core().CreateAccount(poolAddr, nil, nil); err != nil {
		return nil, err
	}
	t := &Token{
		Symbol: symbol, Name: name, Creator: creator.Address,
		SupplyUnits: supplyUnits, PoolAddress: poolAddr,
		ReserveToken: liquidityTokenUnits, ReserveZer0: liquidityZer0Uzer0,
		balances: map[string]int64{}, shares: map[string]int64{},
		receipts: map[uint64]SellReceipt{}, buyReceipts: map[uint64]BuyReceipt{},
	}
	t.balances[creator.Address] = supplyUnits - liquidityTokenUnits
	acc.LiquidUzer0 -= liquidityZer0Uzer0
	c.core().Accounts[poolAddr].LiquidUzer0 += liquidityZer0Uzer0
	shares := isqrt(liquidityTokenUnits / 1000 * (liquidityZer0Uzer0 / 1000))
	if shares == 0 {
		shares = 1
	}
	t.shares[creator.Address] = shares
	t.TotalShares = shares
	c.tokens[symbol] = t
	t.recordObs(c.Now())
	c.log("create_token", creator.Address, fmt.Sprintf("%s supply=%d pool=%d/%d", symbol, supplyUnits, liquidityTokenUnits, liquidityZer0Uzer0))
	return t, nil
}

// MintToken always fails: factory supply is fixed at creation.
func (c *Chain) MintToken(creator *emission.Miner, symbol string, units int64) error {
	if _, ok := c.tokens[symbol]; !ok {
		return ErrTokenNotFound
	}
	return ErrFixedSupply
}

// Token returns the token record (read-only view for callers).
func (c *Chain) Token(symbol string) (*Token, error) {
	t, ok := c.tokens[symbol]
	if !ok {
		return nil, ErrTokenNotFound
	}
	return t, nil
}

// TokenBalance is the public balance query.
func (c *Chain) TokenBalance(symbol, addr string) int64 {
	if t, ok := c.tokens[symbol]; ok {
		return t.balances[addr]
	}
	return 0
}

// TransferToken moves token units between accounts.
func (c *Chain) TransferToken(from *emission.Miner, to, symbol string, units int64) error {
	t, err := c.Token(symbol)
	if err != nil {
		return err
	}
	if units <= 0 {
		return ErrBadAmount
	}
	if _, err := c.account(to); err != nil {
		return err
	}
	if t.balances[from.Address] < units {
		return ErrInsufficient
	}
	t.balances[from.Address] -= units
	t.balances[to] += units
	c.log("transfer_token", from.Address, fmt.Sprintf("%s %d -> %s", symbol, units, to))
	return nil
}

// AddLiquidityToken locks more TOKEN+ZER0 into the pool forever.
func (c *Chain) AddLiquidityToken(m *emission.Miner, symbol string, tokenUnits, zer0Uzer0 int64) (int64, error) {
	t, err := c.Token(symbol)
	if err != nil {
		return 0, err
	}
	if tokenUnits <= 0 || zer0Uzer0 <= 0 {
		return 0, ErrBadAmount
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return 0, err
	}
	if t.balances[m.Address] < tokenUnits || acc.LiquidUzer0 < zer0Uzer0 {
		return 0, ErrInsufficient
	}
	byT := mulDiv(tokenUnits, t.TotalShares, t.ReserveToken)
	byZ := mulDiv(zer0Uzer0, t.TotalShares, t.ReserveZer0)
	minted := byT
	if byZ < minted {
		minted = byZ
	}
	t.balances[m.Address] -= tokenUnits
	acc.LiquidUzer0 -= zer0Uzer0
	c.core().Accounts[t.PoolAddress].LiquidUzer0 += zer0Uzer0
	t.ReserveToken += tokenUnits
	t.ReserveZer0 += zer0Uzer0
	t.shares[m.Address] += minted
	t.TotalShares += minted
	t.version++
	t.recordObs(c.Now())
	c.log("add_liquidity", m.Address, fmt.Sprintf("%s %d/%d", symbol, tokenUnits, zer0Uzer0))
	return minted, nil
}

// RemoveLiquidityToken always fails: liquidity is locked forever.
func (c *Chain) RemoveLiquidityToken(m *emission.Miner, symbol string, shares int64) error {
	return ErrLiquidityLocked
}

func (t *Token) spotScaled() int64 {
	if t.ReserveToken == 0 {
		return 0
	}
	return mulDiv(t.ReserveZer0, priceScale, t.ReserveToken)
}

func (t *Token) recordObs(now int64) {
	if p := t.spotScaled(); p > 0 {
		t.obs = append(t.obs, observation{at: now, price: p})
		cut := now - 48*3600
		i := sort.Search(len(t.obs), func(i int) bool { return t.obs[i].at >= cut })
		t.obs = append([]observation{}, t.obs[i:]...)
	}
}

// referenceScaled is the ATH Ratchet, same rule as Part 7.
func (t *Token) referenceScaled(now int64) int64 {
	var ath int64
	for _, o := range t.obs {
		if o.at < now-24*3600 {
			continue
		}
		decayBps := (now - o.at) / 3600 * 10
		if decayBps > 500 {
			decayBps = 500
		}
		if decayed := o.price * (10_000 - decayBps) / 10_000; decayed > ath {
			ath = decayed
		}
	}
	var twap, weighted, totalW int64
	start := now - 3600
	for i, o := range t.obs {
		end := now
		if i+1 < len(t.obs) {
			end = t.obs[i+1].at
		}
		s := o.at
		if s < start {
			s = start
		}
		if end <= s {
			continue
		}
		weighted += o.price * (end - s)
		totalW += end - s
	}
	if totalW > 0 {
		twap = weighted / totalW
	}
	ref := ath
	if twap > ref {
		ref = twap
	}
	if ref == 0 {
		ref = t.spotScaled()
	}
	return ref
}

func (c *Chain) baseFeeBps(addr string) int64 {
	info, err := c.Dex.Vault.Info(addr)
	if err != nil {
		return BaseFeeBps
	}
	return BaseFeeBps * (10_000 - info.FeeDiscountBps) / 10_000
}

// QuoteSellToken computes the exact receipt for selling TOKEN
// into ZER0, Shield included, before any execution.
func (c *Chain) QuoteSellToken(m *emission.Miner, symbol string, amountInUnits int64) (SellReceipt, error) {
	t, err := c.Token(symbol)
	if err != nil {
		return SellReceipt{}, err
	}
	if amountInUnits <= 0 {
		return SellReceipt{}, ErrBadAmount
	}
	if t.ReserveToken == 0 || t.ReserveZer0 == 0 {
		return SellReceipt{}, ErrNoLiquidity
	}
	if t.balances[m.Address] < amountInUnits {
		return SellReceipt{}, ErrInsufficient
	}
	grossOut := mulDiv(t.ReserveZer0, amountInUnits, t.ReserveToken+amountInUnits)
	execPrice := mulDiv(grossOut, priceScale, amountInUnits)
	ref := t.referenceScaled(c.Now())
	var dropBps int64
	if ref > 0 && execPrice < ref {
		dropBps = (ref - execPrice) * 10_000 / ref
	}
	var shieldBps int64
	if dropBps >= ShieldStartBps {
		shieldBps = dropBps * ShieldMult
		if shieldBps > ShieldCapBps {
			shieldBps = ShieldCapBps
		}
	}
	shieldFee := amountInUnits * shieldBps / 10_000
	burn := shieldFee * BurnShareBps / 10_000
	toLP := shieldFee - burn
	afterShield := amountInUnits - shieldFee
	baseBps := c.baseFeeBps(m.Address)
	baseFee := afterShield * baseBps / 10_000
	netIn := afterShield - baseFee
	var zer0Out int64
	if netIn > 0 {
		zer0Out = mulDiv(t.ReserveZer0, netIn, t.ReserveToken+netIn)
	}
	c.nextID++
	r := SellReceipt{
		ID: c.nextID, Symbol: symbol, Seller: m.Address,
		AmountInUnits: amountInUnits, DropBps: dropBps,
		ShieldFeeBps: shieldBps, ShieldFeeUnits: shieldFee,
		BurnUnits: burn, ToLPUnits: toLP,
		BaseFeeBps: baseBps, BaseFeeUnits: baseFee,
		NetInUnits: netIn, Zer0OutUzer0: zer0Out,
		RefPriceScaled: ref, ExecPriceScaled: execPrice,
		version: t.version,
	}
	t.receipts[r.ID] = r
	return r, nil
}

// ExecuteSellToken executes a quoted receipt exactly as quoted.
func (c *Chain) ExecuteSellToken(m *emission.Miner, symbol string, receiptID uint64, confirmShield bool) (SellReceipt, error) {
	t, err := c.Token(symbol)
	if err != nil {
		return SellReceipt{}, err
	}
	r, ok := t.receipts[receiptID]
	if !ok {
		return SellReceipt{}, ErrNoReceipt
	}
	if r.Seller != m.Address {
		return SellReceipt{}, ErrNotOwner
	}
	if r.version != t.version {
		return SellReceipt{}, ErrStaleReceipt
	}
	if r.ShieldFeeUnits > 0 && !confirmShield {
		return SellReceipt{}, ErrConfirmShield
	}
	if t.balances[m.Address] < r.AmountInUnits {
		return SellReceipt{}, ErrInsufficient
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return SellReceipt{}, err
	}
	t.balances[m.Address] -= r.AmountInUnits
	t.BurnedUnits += r.BurnUnits
	t.ReserveToken += r.ToLPUnits + r.BaseFeeUnits + r.NetInUnits
	t.ReserveZer0 -= r.Zer0OutUzer0
	poolAcc := c.core().Accounts[t.PoolAddress]
	poolAcc.LiquidUzer0 -= r.Zer0OutUzer0
	acc.LiquidUzer0 += r.Zer0OutUzer0
	delete(t.receipts, receiptID)
	t.version++
	t.recordObs(c.Now())
	c.log("sell_token", m.Address, fmt.Sprintf("%s %d shield=%d burn=%d zer0Out=%d", symbol, r.AmountInUnits, r.ShieldFeeUnits, r.BurnUnits, r.Zer0OutUzer0))
	return r, nil
}

// QuoteBuyToken computes the exact receipt for buying TOKEN with
// ZER0. Buys never pay the Shield.
func (c *Chain) QuoteBuyToken(m *emission.Miner, symbol string, zer0InUzer0 int64) (BuyReceipt, error) {
	t, err := c.Token(symbol)
	if err != nil {
		return BuyReceipt{}, err
	}
	if zer0InUzer0 <= 0 {
		return BuyReceipt{}, ErrBadAmount
	}
	if t.ReserveToken == 0 || t.ReserveZer0 == 0 {
		return BuyReceipt{}, ErrNoLiquidity
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return BuyReceipt{}, err
	}
	if acc.LiquidUzer0 < zer0InUzer0 {
		return BuyReceipt{}, ErrInsufficient
	}
	baseBps := c.baseFeeBps(m.Address)
	baseFee := zer0InUzer0 * baseBps / 10_000
	netIn := zer0InUzer0 - baseFee
	tokenOut := mulDiv(t.ReserveToken, netIn, t.ReserveZer0+netIn)
	c.nextID++
	r := BuyReceipt{
		ID: c.nextID, Symbol: symbol, Buyer: m.Address, Zer0InUzer0: zer0InUzer0,
		BaseFeeBps: baseBps, BaseFeeUzer0: baseFee, NetInUzer0: netIn,
		TokenOutUnits: tokenOut, version: t.version,
	}
	t.buyReceipts[r.ID] = r
	return r, nil
}

// ExecuteBuyToken executes a quoted buy by receipt ID only (audit
// C1): amounts come from state, never from the caller. Single use.
func (c *Chain) ExecuteBuyToken(m *emission.Miner, symbol string, receiptID uint64) (BuyReceipt, error) {
	t, err := c.Token(symbol)
	if err != nil {
		return BuyReceipt{}, err
	}
	q, ok := t.buyReceipts[receiptID]
	if !ok {
		return BuyReceipt{}, ErrNoReceipt
	}
	if q.Buyer != m.Address {
		return BuyReceipt{}, ErrNotOwner
	}
	if q.version != t.version {
		return BuyReceipt{}, ErrStaleReceipt
	}
	acc, err := c.account(m.Address)
	if err != nil {
		return BuyReceipt{}, err
	}
	if acc.LiquidUzer0 < q.Zer0InUzer0 {
		return BuyReceipt{}, ErrInsufficient
	}
	acc.LiquidUzer0 -= q.Zer0InUzer0
	c.core().Accounts[t.PoolAddress].LiquidUzer0 += q.Zer0InUzer0
	t.ReserveZer0 += q.Zer0InUzer0 // base fee stays in pool
	t.ReserveToken -= q.TokenOutUnits
	t.balances[m.Address] += q.TokenOutUnits
	delete(t.buyReceipts, receiptID)
	t.version++
	t.recordObs(c.Now())
	c.log("buy_token", m.Address, fmt.Sprintf("%s zer0In=%d tokenOut=%d", q.Symbol, q.Zer0InUzer0, q.TokenOutUnits))
	return q, nil
}

// CreateCollection opens an internal NFT collection, royalty 0.
func (c *Chain) CreateCollection(creator *emission.Miner, symbol, name string, maxSupply int64) (*Collection, error) {
	if !validSymbol(symbol) {
		return nil, ErrBadSymbol
	}
	if _, ok := c.collections[symbol]; ok {
		return nil, ErrCollectionTaken
	}
	if maxSupply <= 0 {
		return nil, ErrBadAmount
	}
	col := &Collection{Symbol: symbol, Name: name, Creator: creator.Address, MaxSupply: maxSupply, RoyaltyBps: 0}
	c.collections[symbol] = col
	c.log("create_collection", creator.Address, fmt.Sprintf("%s max=%d royalty=0", symbol, maxSupply))
	return col, nil
}

// MintNFT mints the next sequential NFT to `to`. Only the
// collection creator mints; max supply is a hard cap.
func (c *Chain) MintNFT(creator *emission.Miner, symbol, to, metadataURI string) (*NFT, error) {
	col, ok := c.collections[symbol]
	if !ok {
		return nil, ErrCollectionNF
	}
	if col.Creator != creator.Address {
		return nil, ErrNotOwner
	}
	if col.Minted >= col.MaxSupply {
		return nil, ErrMaxSupply
	}
	if _, err := c.account(to); err != nil {
		return nil, err
	}
	col.Minted++
	nft := &NFT{Collection: symbol, ID: col.Minted, Owner: to, MetadataURI: metadataURI}
	c.nfts[fmt.Sprintf("%s#%d", symbol, nft.ID)] = nft
	c.log("mint_nft", creator.Address, fmt.Sprintf("%s#%d -> %s", symbol, nft.ID, to))
	return nft, nil
}

// TransferNFT moves an NFT; only its current owner can.
func (c *Chain) TransferNFT(owner *emission.Miner, symbol string, id int64, to string) error {
	nft, ok := c.nfts[fmt.Sprintf("%s#%d", symbol, id)]
	if !ok {
		return ErrNFTNotFound
	}
	if nft.Owner != owner.Address {
		return ErrNotOwner
	}
	if _, err := c.account(to); err != nil {
		return err
	}
	nft.Owner = to
	c.log("transfer_nft", owner.Address, fmt.Sprintf("%s#%d -> %s", symbol, id, to))
	return nil
}

// NFTOwner is the public ownership query.
func (c *Chain) NFTOwner(symbol string, id int64) (string, bool) {
	nft, ok := c.nfts[fmt.Sprintf("%s#%d", symbol, id)]
	if !ok {
		return "", false
	}
	return nft.Owner, true
}

// ---- Explorer (read-only, real state) ----

type AccountView struct {
	Address     string           `json:"address"`
	LiquidUzer0 int64            `json:"liquid_uzer0"`
	UsdtUusdt   int64            `json:"usdt_uusdt"`
	TokenUnits  map[string]int64 `json:"token_units,omitempty"`
	NFTs        []string         `json:"nfts,omitempty"`
}

type TokenView struct {
	Symbol           string `json:"symbol"`
	Name             string `json:"name"`
	Creator          string `json:"creator"`
	SupplyUnits      int64  `json:"supply_units"`
	BurnedUnits      int64  `json:"burned_units"`
	CirculatingUnits int64  `json:"circulating_units"`
	ReserveToken     int64  `json:"reserve_token_units"`
	ReserveZer0      int64  `json:"reserve_zer0_uzer0"`
	SpotScaled       int64  `json:"spot_scaled"`
	LiquidityLocked  bool   `json:"liquidity_locked"`
}

type BlockView struct {
	Height int64 `json:"height"`
	Epoch  int64 `json:"epoch"`
	Txs    int   `json:"txs"`
}

// Snapshot is the full explorer view of current real state.
type Snapshot struct {
	ChainID           string         `json:"chain_id"`
	Epoch             int64          `json:"epoch"`
	DevnetHeight      int64          `json:"devnet_height"`
	FactoryHeight     int64          `json:"factory_height"`
	SupplyTotalUzer0  int64          `json:"supply_total_uzer0"`
	CirculatingUzer0  int64          `json:"circulating_uzer0"`
	BurnedUzer0       int64          `json:"burned_uzer0"`
	MiningPoolUzer0   int64          `json:"mining_pool_uzer0"`
	TreasuryUzer0     int64          `json:"treasury_uzer0"`
	EmissionToday     emission.Today `json:"emission_today"`
	DexPool           dex.Info       `json:"dex_pool_zer0_usdt"`
	Tokens            []TokenView    `json:"tokens"`
	Collections       []*Collection  `json:"collections"`
	NFTs              []*NFT         `json:"nfts"`
	Accounts          []AccountView  `json:"accounts"`
	Blocks            []BlockView    `json:"blocks"`
	FactoryTxs        []TxRecord     `json:"factory_txs"`
	SupplyInvariantOK bool           `json:"supply_invariant_ok"`
}

// Explorer builds the snapshot from live state. Nothing estimated.
func (c *Chain) Explorer() Snapshot {
	dev := c.Dex.Vault.Emission.Hybrid.Dev
	snap := Snapshot{
		ChainID:           "zer0-devnet-1",
		Epoch:             dev.Epoch,
		DevnetHeight:      dev.Height,
		FactoryHeight:     c.height,
		SupplyTotalUzer0:  zerocore.SupplyTotal,
		CirculatingUzer0:  c.Dex.CirculatingUzer0(),
		BurnedUzer0:       c.Dex.Info().BurnedUzer0,
		MiningPoolUzer0:   dev.Pool(),
		TreasuryUzer0:     dev.Treasury(),
		EmissionToday:     c.Dex.Vault.Emission.Today(),
		DexPool:           c.Dex.Info(),
		FactoryTxs:        append([]TxRecord{}, c.txs...),
		SupplyInvariantOK: c.CheckSupply(),
	}
	symbols := make([]string, 0, len(c.tokens))
	for s := range c.tokens {
		symbols = append(symbols, s)
	}
	sort.Strings(symbols)
	for _, s := range symbols {
		t := c.tokens[s]
		snap.Tokens = append(snap.Tokens, TokenView{
			Symbol: t.Symbol, Name: t.Name, Creator: t.Creator,
			SupplyUnits: t.SupplyUnits, BurnedUnits: t.BurnedUnits,
			CirculatingUnits: t.CirculatingUnits(),
			ReserveToken:     t.ReserveToken, ReserveZer0: t.ReserveZer0,
			SpotScaled: t.spotScaled(), LiquidityLocked: true,
		})
	}
	for _, col := range c.collections {
		snap.Collections = append(snap.Collections, col)
	}
	sort.Slice(snap.Collections, func(i, j int) bool { return snap.Collections[i].Symbol < snap.Collections[j].Symbol })
	for _, nft := range c.nfts {
		snap.NFTs = append(snap.NFTs, nft)
	}
	sort.Slice(snap.NFTs, func(i, j int) bool {
		if snap.NFTs[i].Collection != snap.NFTs[j].Collection {
			return snap.NFTs[i].Collection < snap.NFTs[j].Collection
		}
		return snap.NFTs[i].ID < snap.NFTs[j].ID
	})
	for _, addr := range c.Dex.Vault.Addresses() {
		av := AccountView{
			Address:     addr,
			LiquidUzer0: c.core().Accounts[addr].LiquidUzer0,
			UsdtUusdt:   c.Dex.UsdtBalance(addr),
		}
		for _, s := range symbols {
			if b := c.tokens[s].balances[addr]; b != 0 {
				if av.TokenUnits == nil {
					av.TokenUnits = map[string]int64{}
				}
				av.TokenUnits[s] = b
			}
		}
		for _, nft := range snap.NFTs {
			if nft.Owner == addr {
				av.NFTs = append(av.NFTs, fmt.Sprintf("%s#%d", nft.Collection, nft.ID))
			}
		}
		snap.Accounts = append(snap.Accounts, av)
	}
	for _, b := range dev.Blocks {
		snap.Blocks = append(snap.Blocks, BlockView{Height: b.Height, Epoch: b.Epoch, Txs: len(b.Txs)})
	}
	return snap
}

// ExplorerJSON renders the snapshot as indented JSON.
func (c *Chain) ExplorerJSON() ([]byte, error) {
	return json.MarshalIndent(c.Explorer(), "", "  ")
}

// ExplorerHTML renders a simple self-contained HTML report.
func (c *Chain) ExplorerHTML() string {
	s := c.Explorer()
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><title>ZER0 Explorer (devnet)</title>")
	b.WriteString("<style>body{background:#0a0a0a;color:#eee;font-family:system-ui;margin:24px}h1{color:#F7931A}table{border-collapse:collapse;margin:12px 0}td,th{border:1px solid #333;padding:6px 10px;text-align:left}code{color:#F7931A}</style></head><body>")
	fmt.Fprintf(&b, "<h1>ZER0 Explorer — %s</h1>", html.EscapeString(s.ChainID))
	fmt.Fprintf(&b, "<p>Epoch %d · devnet height %d · factory txs %d · supply invariant OK: %v</p>",
		s.Epoch, s.DevnetHeight, s.FactoryHeight, s.SupplyInvariantOK)
	fmt.Fprintf(&b, "<p>Supply %d uzer0 · circulating %d · burned %d · mining pool %d · treasury %d</p>",
		s.SupplyTotalUzer0, s.CirculatingUzer0, s.BurnedUzer0, s.MiningPoolUzer0, s.TreasuryUzer0)
	fmt.Fprintf(&b, "<p>Emission today: epoch %d, active miners %d, budget estimate %d uzer0, pool remaining %d uzer0</p>",
		s.EmissionToday.Epoch, s.EmissionToday.ActiveMiners, s.EmissionToday.BudgetEstimateUzer0, s.EmissionToday.PoolRemainingUzer0)
	fmt.Fprintf(&b, "<p>DEX ZER0/USDT: reserve %d uzer0 / %d uUSDT, burned %d uzer0, liquidity locked %v</p>",
		s.DexPool.ReserveZer0Uzer0, s.DexPool.ReserveUsdtUusdt, s.DexPool.BurnedUzer0, s.DexPool.LiquidityLocked)
	b.WriteString("<h2>Tokens</h2><table><tr><th>Symbol</th><th>Supply</th><th>Burned</th><th>Circulating</th><th>Pool TOKEN/ZER0</th><th>Liquidity</th></tr>")
	for _, t := range s.Tokens {
		fmt.Fprintf(&b, "<tr><td><code>%s</code> %s</td><td>%d</td><td>%d</td><td>%d</td><td>%d / %d</td><td>locked forever</td></tr>",
			html.EscapeString(t.Symbol), html.EscapeString(t.Name), t.SupplyUnits, t.BurnedUnits, t.CirculatingUnits, t.ReserveToken, t.ReserveZer0)
	}
	b.WriteString("</table><h2>NFTs</h2><table><tr><th>Item</th><th>Owner</th><th>Metadata</th></tr>")
	for _, n := range s.NFTs {
		fmt.Fprintf(&b, "<tr><td><code>%s#%d</code></td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(n.Collection), n.ID, html.EscapeString(n.Owner), html.EscapeString(n.MetadataURI))
	}
	b.WriteString("</table><h2>Accounts</h2><table><tr><th>Address</th><th>Liquid uzer0</th><th>uUSDT</th><th>Tokens</th><th>NFTs</th></tr>")
	for _, a := range s.Accounts {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%d</td><td>%d</td><td>%v</td><td>%s</td></tr>",
			html.EscapeString(a.Address), a.LiquidUzer0, a.UsdtUusdt, a.TokenUnits, html.EscapeString(strings.Join(a.NFTs, ", ")))
	}
	b.WriteString("</table><h2>Factory transactions</h2><table><tr><th>#</th><th>Kind</th><th>Actor</th><th>Detail</th></tr>")
	for _, tx := range s.FactoryTxs {
		fmt.Fprintf(&b, "<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			tx.Height, html.EscapeString(tx.Kind), html.EscapeString(tx.Actor), html.EscapeString(tx.Detail))
	}
	b.WriteString("</table></body></html>")
	return b.String()
}

func mulDiv(a, b, den int64) int64 {
	if den == 0 {
		return 0
	}
	r := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	r.Quo(r, big.NewInt(den))
	return r.Int64()
}

func isqrt(n int64) int64 {
	if n <= 0 {
		return 0
	}
	return new(big.Int).Sqrt(big.NewInt(n)).Int64()
}
