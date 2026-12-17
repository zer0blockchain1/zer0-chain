// Sybil attack simulation (Part 4 deliverable: "simulacao de ataque
// Sybil publicada"). This is an analytical model over the Part 1
// emission formulas, NOT a money path: float64 is used here and only
// here, to report shares and orders of magnitude. The chain itself
// stays integer-only (zerocore).
//
// Model: H honest miners and A attacker devices, each producing the
// reference 57,600 fragments/day (phone, 2 frag/s x 8h), weight 1.0x,
// pool full (R = R0). Daily budget B = min(B_max, E_ref*sqrt(N/N_ref))
// with N = H+A; per-fragment reward r = min(r_max, B/F); attacker
// captures the pro-rata share A/(H+A) of what is actually paid.
//
// The question attestation answers: without it, A is emulators at
// ~zero marginal cost; with it, A must be real attested devices, so
// capturing a share means buying and running that many phones.
package ghost

import "math"

// Emission constants mirrored from zerocore.DefaultParams (spec
// Part 1, section 2), in whole ZER0 for readability.
const (
	simERef      = 150_000.0 // ZER0/day at NRef, pool full
	simNRef      = 10_000.0
	simBMax      = 600_000.0
	simRMax      = 0.0015 // ZER0 per fragment
	simFragRef   = 57_600.0
	simDeviceCap = 100_000.0
	simBeta      = 0.5
	simBetaLow   = 0.35 // governance valve if Sybil pressure grows
	simWeightMax = 1.25
)

// SybilScenario is one row of the simulation.
type SybilScenario struct {
	Honest          float64 // honest miners H
	Attacker        float64 // attacker devices A (equivalent miners)
	Share           float64 // A/(H+A), fraction of paid emission captured
	Budget          float64 // B, ZER0/day
	Paid            float64 // actually emitted (r_max may hold some back)
	AttackerPerDay  float64 // ZER0/day captured by the attacker
	PerHonestPerDay float64 // ZER0/day each honest miner keeps
	PerDevicePerDay float64 // ZER0/day per attacker device
}

// Simulate computes one scenario. attackerFragPerDay lets a desktop
// attacker claim up to the 100,000 cap instead of the phone reference.
func Simulate(honest, attacker, attackerFragPerDay float64) SybilScenario {
	if attackerFragPerDay > simDeviceCap {
		attackerFragPerDay = simDeviceCap
	}
	honestFrag := honest * simFragRef
	attackerFrag := attacker * attackerFragPerDay
	totalFrag := honestFrag + attackerFrag
	nEff := totalFrag / simFragRef
	budget := simERef * math.Pow(nEff/simNRef, simBeta)
	if budget > simBMax {
		budget = simBMax
	}
	r := budget / totalFrag
	if r > simRMax {
		r = simRMax
	}
	paid := r * totalFrag
	share := attackerFrag / totalFrag
	s := SybilScenario{
		Honest: honest, Attacker: attacker, Share: share,
		Budget: budget, Paid: paid, AttackerPerDay: paid * share,
	}
	if honest > 0 {
		s.PerHonestPerDay = paid * (1 - share) / honest
	}
	if attacker > 0 {
		s.PerDevicePerDay = s.AttackerPerDay / attacker
	}
	return s
}

// DevicesForShare returns how many equivalent attacker devices are
// needed to capture the given share against H honest miners, when
// each attacker device produces fragPerDay fragments.
func DevicesForShare(honest, share, fragPerDay float64) float64 {
	if fragPerDay > simDeviceCap {
		fragPerDay = simDeviceCap
	}
	// share = A*f / (H*57600 + A*f)  =>  A = share*H*57600 / ((1-share)*f)
	return share * honest * simFragRef / ((1 - share) * fragPerDay)
}

// BudgetGrowthFactor is how much the daily budget grows when the
// equivalent-miner count multiplies by mult, for a given beta.
// beta=0.5: doubling N grows B by ~1.41x; beta=0.35: ~1.27x. The
// attacker mostly dilutes honest miners inside a slowly growing
// budget — and the EMA-14 + weekly clamp of +-7.5% delay even that.
func BudgetGrowthFactor(mult, beta float64) float64 {
	return math.Pow(mult, beta)
}

// SybilTable builds the published table: for each honest network
// size, the attacker devices needed for 10%/25%/50% capture and what
// that capture pays per day (phone-equivalent devices).
func SybilTable() []SybilScenario {
	var rows []SybilScenario
	for _, honest := range []float64{100, 1_000, 10_000} {
		for _, share := range []float64{0.10, 0.25, 0.50} {
			a := DevicesForShare(honest, share, simFragRef)
			rows = append(rows, Simulate(honest, a, simFragRef))
		}
	}
	return rows
}
