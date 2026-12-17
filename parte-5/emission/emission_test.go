package emission

import (
	"testing"

	zerocore "zer0core"
)

// Day 0 with 100 attested phones charging 8h pays exactly the
// Part 1 vector: 86.40 ZER0 each (r_max active), into hybrid
// accounts, pool debited only by what was paid.
func TestExactPaymentIntoHybridAccounts(t *testing.T) {
	chain, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var miners []*Miner
	for i := 0; i < 100; i++ {
		m, err := chain.AddMiner(deviceID(i))
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Address) < 3 || m.Address[:3] != "z0h" {
			t.Fatalf("endereco nao hibrido: %s", m.Address)
		}
		miners = append(miners, m)
	}
	// Public estimate before closing: pool full, budget projected.
	today := chain.Today()
	if today.PoolRemainingUzer0 != zerocore.PoolGenesis || today.ActiveMiners != 100 {
		t.Fatalf("today inesperado: %+v", today)
	}
	if today.BudgetEstimateUzer0 <= 0 || today.RewardPerFragmentEstimate <= 0 {
		t.Fatalf("estimativa publica vazia: %+v", today)
	}
	for _, m := range miners {
		if err := chain.Mine(m, 8); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := chain.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if rep.MinersPaid != 100 || rep.PerPhoneUzer0 != 86_400_000 {
		t.Fatalf("pagamento fora do vetor: %+v", rep)
	}
	if rep.PaidUzer0 != 100*86_400_000 || rep.PaidUzer0 > rep.BudgetUzer0 {
		t.Fatalf("pago %d orcamento %d", rep.PaidUzer0, rep.BudgetUzer0)
	}
	for _, m := range miners {
		if bal, _ := chain.Balance(m.Address); bal != 86_400_000 {
			t.Fatalf("saldo hibrido %d, esperado 86400000", bal)
		}
	}
	if chain.Pool() != zerocore.PoolGenesis-rep.PaidUzer0 {
		t.Fatalf("pool %d", chain.Pool())
	}
	if !chain.CheckSupply() {
		t.Fatal("supply violado")
	}
	// Emission is spendable only with both hybrid signatures.
	if err := chain.Transfer(miners[0], miners[1].Address, 1_000_000); err != nil {
		t.Fatalf("transferencia hibrida recusada: %v", err)
	}
	if bal, _ := chain.Balance(miners[1].Address); bal != 87_400_000 {
		t.Fatalf("saldo apos transferencia %d", bal)
	}
}

// Sybil: emulators cannot register, capture exactly 0, and honest
// miners are paid as if the farm did not exist.
func TestSybilCapturesZero(t *testing.T) {
	chain, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var honest []*Miner
	for i := 0; i < 100; i++ {
		m, err := chain.AddMiner(deviceID(i))
		if err != nil {
			t.Fatal(err)
		}
		honest = append(honest, m)
	}
	for i := 0; i < 1_000; i++ {
		if _, err := chain.AddEmulatorMiner(emuID(i)); err == nil {
			t.Fatalf("emulador %d registrou: anti-Sybil quebrado", i)
		}
	}
	for _, m := range honest {
		if err := chain.Mine(m, 8); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := chain.CloseDay()
	if err != nil {
		t.Fatal(err)
	}
	if rep.MinersPaid != 100 || rep.PerPhoneUzer0 != 86_400_000 {
		t.Fatalf("fazenda Sybil afetou pagamento honesto: %+v", rep)
	}
	if !chain.CheckSupply() {
		t.Fatal("supply violado")
	}
}

// Automatic epochs: Tick closes every elapsed day in order; empty
// days emit 0; the clock never goes backwards.
func TestAutomaticEpochs(t *testing.T) {
	chain, err := New()
	if err != nil {
		t.Fatal(err)
	}
	m, err := chain.AddMiner("phone-0")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Mine(m, 8); err != nil {
		t.Fatal(err)
	}
	closed, err := chain.Tick(3*86_400 + 100) // 3 full days elapsed
	if err != nil {
		t.Fatal(err)
	}
	if len(closed) != 3 || chain.Epoch() != 3 {
		t.Fatalf("epochs automaticos: %d fechados, epoch atual %d", len(closed), chain.Epoch())
	}
	if closed[0].PaidUzer0 != 86_400_000 {
		t.Fatalf("dia 0 pagou %d", closed[0].PaidUzer0)
	}
	if closed[1].PaidUzer0 != 0 || closed[2].PaidUzer0 != 0 {
		t.Fatalf("dia vazio emitiu: %+v", closed)
	}
	if _, err := chain.Tick(10); err == nil {
		t.Fatal("relogio para tras aceito")
	}
	if !chain.CheckSupply() {
		t.Fatal("supply violado")
	}
}

// The plan's Part 5 test: 30 accelerated days, 100 -> 10,000
// miners. No day emits above budget, pool never negative, supply
// intact, per-phone reward falls as the network grows.
func TestThirtyDaysGrowth(t *testing.T) {
	chain, days, err := SimulateGrowth(30, 100, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 30 || days[29].Miners != 10_000 {
		t.Fatalf("simulacao incompleta: %d dias, ultimo %+v", len(days), days[len(days)-1])
	}
	prevPool := zerocore.PoolGenesis
	for i, d := range days {
		if i > 0 {
			// I10 smoothness: no budget cliff or rebound day to day.
			prev := days[i-1].BudgetUzer0
			if d.BudgetUzer0 > prev*108/100 || d.BudgetUzer0 < prev*92/100 {
				t.Fatalf("dia %d orcamento saltou: %d -> %d", d.Day, prev, d.BudgetUzer0)
			}
		}
		if d.PaidUzer0 > d.BudgetUzer0 {
			t.Fatalf("dia %d emitiu acima do orcamento: %d > %d", d.Day, d.PaidUzer0, d.BudgetUzer0)
		}
		if d.PoolAfter < 0 || d.PoolAfter >= prevPool {
			t.Fatalf("dia %d pool invalido: %d (antes %d)", d.Day, d.PoolAfter, prevPool)
		}
		if d.PerPhoneUzer0 <= 0 {
			t.Fatalf("dia %d celular sem recompensa", d.Day)
		}
		prevPool = d.PoolAfter
	}
	if days[0].PerPhoneUzer0 != 86_400_000 {
		t.Fatalf("dia 0 fora do vetor: %d", days[0].PerPhoneUzer0)
	}
	if days[29].PerPhoneUzer0 >= days[0].PerPhoneUzer0 {
		t.Fatalf("recompensa nao caiu com crescimento: %d -> %d",
			days[0].PerPhoneUzer0, days[29].PerPhoneUzer0)
	}
	if !chain.CheckSupply() {
		t.Fatal("supply violado apos 30 dias")
	}
	t.Logf("dia0: %d mineradores, %d uzer0/celular | dia29: %d mineradores, %d uzer0/celular, pool %d",
		days[0].Miners, days[0].PerPhoneUzer0, days[29].Miners, days[29].PerPhoneUzer0, days[29].PoolAfter)
}

func deviceID(i int) string { return "phone-" + itoa(i) }
func emuID(i int) string    { return "emu-" + itoa(i) }

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
