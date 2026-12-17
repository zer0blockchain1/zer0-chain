package devnet

import (
	"fmt"
	"testing"

	zerocore "zer0core"
)

// genesisForTest explicitly injects the permissive test verifier
// (audit A2: core default rejects all proofs; production assembly
// injects via ghost.NewEngine).
func genesisForTest() (*Chain, error) {
	c, err := Genesis()
	if err == nil {
		c.Core.VerifyProof = zerocore.AcceptNonEmptyProof
	}
	return c, err
}

func mineDay(t *testing.T, c *Chain, miners int) zerocore.EpochResult {
	t.Helper()
	start, _ := c.EpochWindow(c.Epoch)
	for i := 0; i < miners; i++ {
		w := fmt.Sprintf("wallet-%05d", i)
		err := c.SubmitBatch(zerocore.Batch{
			DeviceID: "phone-" + w, Wallet: w, Epoch: c.Epoch,
			WindowStart: start, WindowEnd: start + 8*3600,
			Quantity: 57_600, Proof: []byte("proof"), Nonce: 1,
		})
		if err != nil {
			t.Fatalf("lote %s: %v", w, err)
		}
	}
	res, err := c.CloseDay()
	if err != nil {
		t.Fatalf("fechar dia: %v", err)
	}
	return res
}

func TestGenesis7030(t *testing.T) {
	c, err := genesisForTest()
	if err != nil {
		t.Fatal(err)
	}
	if c.Pool() != 700_000_000*zerocore.Uzer0PerZer0 {
		t.Fatalf("pool genesis: %d", c.Pool())
	}
	if c.Treasury() != 300_000_000*zerocore.Uzer0PerZer0 {
		t.Fatalf("tesouraria genesis: %d", c.Treasury())
	}
	if c.BountyReserve != 5_000_000*zerocore.Uzer0PerZer0 {
		t.Fatalf("reserva bounty: %d", c.BountyReserve)
	}
	if !c.CheckSupply() {
		t.Fatal("supply genesis")
	}
}

func TestFullDayExactPayments(t *testing.T) {
	c, _ := genesisForTest()
	const miners = 100
	for i := 0; i < miners; i++ {
		w := fmt.Sprintf("wallet-%05d", i)
		if err := c.RegisterMiner(w, "phone-"+w, zerocore.Mobile); err != nil {
			t.Fatal(err)
		}
	}
	res := mineDay(t, c, miners)
	// Vetor da Parte 1: 100 celulares 8h -> 86,40 ZER0 cada, pago 8.640.
	if res.Paid != 8_640*zerocore.Uzer0PerZer0 {
		t.Fatalf("pago total: %s, esperado 8640", FormatZer0(res.Paid))
	}
	for _, p := range res.Payments {
		if p.Uzer0 != 86_400_000 {
			t.Fatalf("%s recebeu %s, esperado 86.400000", p.Wallet, FormatZer0(p.Uzer0))
		}
		bal, _ := c.Balance(p.Wallet)
		if bal != p.Uzer0 {
			t.Fatalf("saldo %s: %d != pagamento %d", p.Wallet, bal, p.Uzer0)
		}
	}
	if c.Pool() != zerocore.PoolGenesis-res.Paid {
		t.Fatal("pool apos pagamento")
	}
	if !c.CheckSupply() {
		t.Fatal("supply apos dia completo")
	}
}

func TestThreeDaysAndTransfer(t *testing.T) {
	c, _ := genesisForTest()
	const miners = 1_000
	for i := 0; i < miners; i++ {
		w := fmt.Sprintf("wallet-%05d", i)
		if err := c.RegisterMiner(w, "phone-"+w, zerocore.Mobile); err != nil {
			t.Fatal(err)
		}
	}
	var paidTotal int64
	for day := 0; day < 3; day++ {
		res := mineDay(t, c, miners)
		paidTotal += res.Paid
		if !c.CheckSupply() {
			t.Fatalf("supply dia %d", day)
		}
		t.Logf("dia %d: pago %s ZER0, pool %s", day, FormatZer0(res.Paid), FormatZer0(c.Pool()))
	}
	// Dia 1 vetor Parte 1: 1.000 mineradores -> 47,43 cada aprox.
	bal0, _ := c.Balance("wallet-00000")
	if bal0 <= 0 {
		t.Fatal("saldo zerado apos 3 dias")
	}
	if err := c.Transfer("wallet-00000", "wallet-00001", 1_000_000); err != nil {
		t.Fatal(err)
	}
	b0, _ := c.Balance("wallet-00000")
	b1, _ := c.Balance("wallet-00001")
	if b0 != bal0-1_000_000 || b1 != bal0+1_000_000 {
		t.Fatalf("transferencia: %d %d", b0, b1)
	}
	if err := c.Transfer("wallet-00000", "wallet-00001", b0+1); err == nil {
		t.Fatal("transferencia acima do saldo aceita")
	}
	if !c.CheckSupply() {
		t.Fatal("supply final")
	}
	if c.Pool() != zerocore.PoolGenesis-paidTotal {
		t.Fatal("pool != genesis - pago total")
	}
}
