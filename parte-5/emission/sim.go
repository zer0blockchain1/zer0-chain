package emission

import (
	"fmt"
	"math"
)

// SimDay is one simulated day of network growth.
type SimDay struct {
	Day           int64
	Miners        int
	BudgetUzer0   int64
	PaidUzer0     int64
	PerPhoneUzer0 int64 // one phone charging 8h
	PoolAfter     int64
}

// SimulateGrowth runs `days` epochs while the miner count grows
// exponentially from `from` to `to` miners. Every miner is a real
// hybrid account with an attested device mining 8h/day through the
// full Part 4 gates — nothing is shortcut, so the numbers are the
// chain's numbers, not a spreadsheet's.
func SimulateGrowth(days int, from, to int) (*Chain, []SimDay, error) {
	if days <= 0 || from <= 0 || to < from {
		return nil, nil, fmt.Errorf("parametros invalidos: days=%d from=%d to=%d", days, from, to)
	}
	chain, err := New()
	if err != nil {
		return nil, nil, err
	}
	var miners []*Miner
	add := func(target int) error {
		for len(miners) < target {
			m, err := chain.AddMiner(fmt.Sprintf("phone-%d", len(miners)))
			if err != nil {
				return err
			}
			miners = append(miners, m)
		}
		return nil
	}
	out := make([]SimDay, 0, days)
	for d := 0; d < days; d++ {
		target := to
		if days > 1 {
			frac := float64(d) / float64(days-1)
			target = int(math.Round(float64(from) * math.Pow(float64(to)/float64(from), frac)))
		}
		if err := add(target); err != nil {
			return chain, out, err
		}
		for _, m := range miners {
			if err := chain.Mine(m, 8); err != nil {
				return chain, out, fmt.Errorf("dia %d miner %s: %w", d, m.DeviceID, err)
			}
		}
		rep, err := chain.CloseDay()
		if err != nil {
			return chain, out, err
		}
		out = append(out, SimDay{
			Day: rep.Epoch, Miners: len(miners),
			BudgetUzer0: rep.BudgetUzer0, PaidUzer0: rep.PaidUzer0,
			PerPhoneUzer0: rep.PerPhoneUzer0, PoolAfter: rep.PoolAfterUzer0,
		})
	}
	return chain, out, nil
}
