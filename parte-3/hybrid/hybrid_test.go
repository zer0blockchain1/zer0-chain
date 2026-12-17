package hybrid

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"

	"zer0devnet/devnet"
)

func mustGen(t *testing.T) *KeyPair {
	t.Helper()
	kp, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	return kp
}

func TestHybridSignVerifyAndSizes(t *testing.T) {
	kp := mustGen(t)
	pub := kp.Public()
	if len(pub.ECDSA) != 33 {
		t.Fatalf("ECDSA pub = %d bytes, esperado 33", len(pub.ECDSA))
	}
	if len(pub.MLDSA) != 1952 {
		t.Fatalf("ML-DSA-65 pub = %d bytes, esperado 1952 (FIPS 204)", len(pub.MLDSA))
	}
	addr := Address(pub)
	tx := Tx{ChainID: devnet.ChainID, From: addr, To: "z0hdestino", Amount: 1_500_000, Nonce: 0}
	stx, err := kp.Sign(tx)
	if err != nil {
		t.Fatal(err)
	}
	if len(stx.SigMLDSA) != 3309 {
		t.Fatalf("ML-DSA-65 sig = %d bytes, esperado 3309", len(stx.SigMLDSA))
	}
	if err := Verify(stx); err != nil {
		t.Fatalf("assinatura valida recusada: %v", err)
	}
}

func TestTamperedOrSingleSignatureRejected(t *testing.T) {
	kp := mustGen(t)
	addr := Address(kp.Public())
	tx := Tx{ChainID: devnet.ChainID, From: addr, To: "z0hdestino", Amount: 100, Nonce: 0}
	stx, err := kp.Sign(tx)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string]func(*SignedTx){
		"valor adulterado":   func(s *SignedTx) { s.Tx.Amount = 999_999 },
		"sig ECDSA mexida":   func(s *SignedTx) { s.SigECDSA[len(s.SigECDSA)-1] ^= 1 },
		"sig MLDSA mexida":   func(s *SignedTx) { s.SigMLDSA[100] ^= 1 },
		"sem ECDSA":          func(s *SignedTx) { s.SigECDSA = nil },
		"sem MLDSA":          func(s *SignedTx) { s.SigMLDSA = nil },
		"chave ML trocada":   func(s *SignedTx) { s.Pub.MLDSA = mustGen(t).Public().MLDSA },
		"endereco trocado":   func(s *SignedTx) { s.Tx.From = Address(mustGen(t).Public()) },
		"destino adulterado": func(s *SignedTx) { s.Tx.To = "z0hatacante" },
	}
	for name, mutate := range cases {
		bad := stx
		bad.SigECDSA = append([]byte(nil), stx.SigECDSA...)
		bad.SigMLDSA = append([]byte(nil), stx.SigMLDSA...)
		bad.Pub.MLDSA = append([]byte(nil), stx.Pub.MLDSA...)
		mutate(&bad)
		if err := Verify(bad); err == nil {
			t.Errorf("%s: aceito, deveria recusar", name)
		}
	}
}

func TestChainTransferAndReplay(t *testing.T) {
	c, err := NewChain()
	if err != nil {
		t.Fatal(err)
	}
	alice, bob := mustGen(t), mustGen(t)
	aAddr, bAddr := Address(alice.Public()), Address(bob.Public())
	if err := c.FundForTest(aAddr, 10_000_000); err != nil { // 10 ZER0
		t.Fatal(err)
	}
	tx := Tx{ChainID: devnet.ChainID, From: aAddr, To: bAddr, Amount: 3_000_000, Nonce: 0}
	stx, err := alice.Sign(tx)
	if err != nil {
		t.Fatal(err)
	}
	// Adulterada primeiro: nada muda.
	bad := stx
	bad.SigMLDSA = append([]byte(nil), stx.SigMLDSA...)
	bad.SigMLDSA[0] ^= 1
	if err := c.Transfer(bad); err == nil {
		t.Fatal("transferencia adulterada aceita")
	}
	if bal, _ := c.Balance(aAddr); bal != 10_000_000 {
		t.Fatalf("saldo mudou apos recusa: %d", bal)
	}
	// Valida: executa.
	if err := c.Transfer(stx); err != nil {
		t.Fatalf("transferencia valida recusada: %v", err)
	}
	if bal, _ := c.Balance(bAddr); bal != 3_000_000 {
		t.Fatalf("bob = %d, esperado 3000000", bal)
	}
	// Replay da mesma tx: nonce ja usado.
	if err := c.Transfer(stx); err == nil {
		t.Fatal("replay aceito")
	}
	if !c.Dev.CheckSupply() {
		t.Fatal("supply violado")
	}
}

func TestMigrationLegacyToHybrid(t *testing.T) {
	c, err := NewChain()
	if err != nil {
		t.Fatal(err)
	}
	oldEC, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	legacy := LegacyAddress(elliptic.MarshalCompressed(elliptic.P256(), oldEC.X, oldEC.Y))
	if err := c.FundForTest(legacy, 5_000_000); err != nil {
		t.Fatal(err)
	}
	kp, mig, err := Migrate(oldEC)
	if err != nil {
		t.Fatal(err)
	}
	// Migracao adulterada recusa.
	badMig := mig
	badMig.SigNewML = append([]byte(nil), mig.SigNewML...)
	badMig.SigNewML[10] ^= 1
	if _, err := c.MigrateAccount(badMig); err == nil {
		t.Fatal("migracao adulterada aceita")
	}
	newAddr, err := c.MigrateAccount(mig)
	if err != nil {
		t.Fatal(err)
	}
	if newAddr != Address(kp.Public()) {
		t.Fatal("endereco novo nao bate com as chaves")
	}
	if bal, _ := c.Balance(newAddr); bal != 5_000_000 {
		t.Fatalf("saldo migrado = %d, esperado 5000000", bal)
	}
	if bal, _ := c.Balance(legacy); bal != 0 {
		t.Fatalf("legado deveria zerar, tem %d", bal)
	}
	// Segunda migracao da mesma conta: recusa.
	if _, err := c.MigrateAccount(mig); err == nil {
		t.Fatal("migracao duplicada aceita")
	}
	// E a conta nova transfere com as duas assinaturas.
	bob := mustGen(t)
	tx := Tx{ChainID: devnet.ChainID, From: newAddr, To: Address(bob.Public()), Amount: 1_000_000, Nonce: 0}
	stx, err := kp.Sign(tx)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Transfer(stx); err != nil {
		t.Fatalf("transferencia pos-migracao recusada: %v", err)
	}
}
