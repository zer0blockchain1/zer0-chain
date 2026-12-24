package app

import "encoding/json"

// patchDefaultGenesis applies ZER0 identity to the SDK default genesis:
// native denom uzer0 everywhere, fixed supply (mint inflation zero —
// emission comes from the 70% pool via x/emission, never from x/mint),
// and ML-DSA-65 as the only validator consensus key type (testnet has
// no IBC; see MEMORANDO-COSMOS-DECISAO.md).
func patchDefaultGenesis(genesis map[string]json.RawMessage) map[string]json.RawMessage {
	patch := func(module string, fn func(map[string]any)) {
		raw, ok := genesis[module]
		if !ok || len(raw) == 0 {
			return
		}
		var state map[string]any
		if err := json.Unmarshal(raw, &state); err != nil {
			panic(err)
		}
		fn(state)
		out, err := json.Marshal(state)
		if err != nil {
			panic(err)
		}
		genesis[module] = out
	}
	params := func(state map[string]any) map[string]any {
		p, _ := state["params"].(map[string]any)
		if p == nil {
			p = map[string]any{}
			state["params"] = p
		}
		return p
	}

	patch("staking", func(s map[string]any) { params(s)["bond_denom"] = BondDenom })
	patch("mint", func(s map[string]any) {
		p := params(s)
		p["mint_denom"] = BondDenom
		p["inflation_rate_change"] = "0.000000000000000000"
		p["inflation_max"] = "0.000000000000000000"
		p["inflation_min"] = "0.000000000000000000"
		if minter, ok := s["minter"].(map[string]any); ok {
			minter["inflation"] = "0.000000000000000000"
		}
	})
	patch("gov", func(s map[string]any) {
		if deps, ok := params(s)["min_deposit"].([]any); ok {
			for _, d := range deps {
				if coin, ok := d.(map[string]any); ok {
					coin["denom"] = BondDenom
				}
			}
		}
	})
	patch("bank", func(s map[string]any) {
		s["denom_metadata"] = []any{map[string]any{
			"description": "ZER0 native token (testnet, sem valor)",
			"denom_units": []any{
				map[string]any{"denom": "uzer0", "exponent": 0, "aliases": []any{"microzer0"}},
				map[string]any{"denom": "ZER0", "exponent": 6, "aliases": []any{}},
			},
			"base": "uzer0", "display": "ZER0", "name": "ZER0", "symbol": "ZER0",
			"uri": "", "uri_hash": "",
		}}
	})
	patch("consensus", func(s map[string]any) {
		if p, ok := s["params"].(map[string]any); ok {
			if v, ok := p["validator"].(map[string]any); ok {
				v["pub_key_types"] = []any{"ml_dsa_65"}
			}
		}
	})
	return genesis
}
