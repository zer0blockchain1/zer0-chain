// Demo da Parte 4: minerador legitimo (celular carregando, device
// atestado) vs emulador Sybil recusado, fechando o dia na devnet da
// Parte 2. Verificador de atestacao de DEVNET (nao producao): ver
// ghost/attestation.go e o README.
package main

import (
	"crypto/ecdsa"
	"fmt"
	"log"

	zerocore "zer0core"
	"zer0devnet/devnet"
	"zer0ghost/ghost"
)

func main() {
	chain, err := devnet.Genesis()
	if err != nil {
		log.Fatal(err)
	}
	now := int64(36_000) // dentro do epoch 0 [0, 86400)
	clock := func() int64 { return now }
	verifier := ghost.NewDevnetVerifier(clock)
	engine := ghost.NewEngine(chain, verifier, ghost.DefaultConfig(), clock)
	token := []byte("devnet-token")
	keys := map[string]*ecdsa.PrivateKey{}

	register := func(wallet, device string, profile ghost.DevnetProfile) error {
		priv, err := ghost.GenerateDeviceKey()
		if err != nil {
			return err
		}
		verifier.Profiles[ghost.KeyIDOf(&priv.PublicKey)] = profile
		ch, err := engine.IssueChallenge(wallet, device)
		if err != nil {
			return err
		}
		if err := engine.RegisterMiner(wallet, device, zerocore.Mobile, ghost.PlatformDevnet, &priv.PublicKey, ch.Nonce, token); err != nil {
			return err
		}
		keys[device] = priv // em producao a chave vive no TEE/Secure Enclave
		return nil
	}
	submit := func(wallet, device string, qty uint64, charging bool, nonce uint64) error {
		ch, err := engine.IssueChallenge(wallet, device)
		if err != nil {
			return err
		}
		p := ghost.BatchPayload{
			Wallet: wallet, DeviceID: device, Epoch: chain.Epoch,
			WindowStart: 0, WindowEnd: 28_800, Quantity: qty,
			Charging: charging, BatchNonce: nonce, ChallengeNonce: ch.Nonce,
		}
		sig, err := ghost.SignBatch(keys[device], p)
		if err != nil {
			return err
		}
		return engine.SubmitBatch(ghost.SignedBatch{Payload: p, Signature: sig, AttestationToken: token})
	}

	fmt.Println("== ZER0 Ghost Mining (Parte 4, devnet) ==")

	// 1. Alice: celular real atestado, carregando.
	if err := register("alice", "phone-alice", ghost.GoodMobileProfile(true)); err != nil {
		log.Fatal(err)
	}
	fmt.Println("alice: device atestado registrado (1 wallet = 1 miner ativo)")
	if err := submit("alice", "phone-alice", 57_600, true, 1); err != nil {
		log.Fatal(err)
	}
	fmt.Println("alice: lote de 57.600 fragmentos (8h a 2 frag/s, carregando) aceito")

	// Replay do mesmo lote: desafio ja queimado.
	if err := submit("alice", "phone-alice", 57_600, true, 1); err != nil {
		fmt.Printf("alice: replay recusado -> %v\n", err)
	}

	// 2. Mallory: fazenda de emuladores, sem atestacao valida.
	if err := register("mallory", "emu-0001", ghost.EmulatorProfile()); err != nil {
		fmt.Printf("mallory: emulador recusado no registro -> %v\n", err)
	}

	// 3. Bob: celular real, mas fora da tomada.
	if err := register("bob", "phone-bob", ghost.GoodMobileProfile(false)); err != nil {
		log.Fatal(err)
	}
	if err := submit("bob", "phone-bob", 57_600, false, 1); err != nil {
		fmt.Printf("bob: sem carregar, lote recusado -> %v\n", err)
	}

	// 4. Fechamento do dia: so fragmentos atestados pagam.
	res, err := engine.CloseDay()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("\nfechamento epoch %d: orcamento %s ZER0 | pago %s | pool restante %s | supply ok=%v\n",
		res.Epoch, devnet.FormatZer0(res.Budget), devnet.FormatZer0(res.Paid),
		devnet.FormatZer0(res.PoolAfter), chain.CheckSupply())
	for _, pay := range res.Payments {
		fmt.Printf("  %s: %d fragmentos efetivos -> %s ZER0\n",
			pay.Wallet, pay.Effective, devnet.FormatZer0(pay.Uzer0))
	}
	fmt.Println("\nemulador e lote sem carga: 0 fragmentos, 0 pagamento.")
	fmt.Println("simulacao Sybil completa: go run ./cmd/sybil (relatorio em SIBYL.md)")
}
