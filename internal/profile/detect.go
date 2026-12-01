package profile

import "slices"

// Running returns the games whose server seems to be running, best
// guess first, so a host can pick from what's already up instead of a
// list. has reports whether something listens on a port.
//
// A game counts when its first port is open. Games share ports (7777
// is Terraria, Satisfactory and Unreal Tournament), so a game with
// more of its ports open wins, and the others on its port are left
// out. Games that tie are all returned.
func Running(ps []*Profile, has func(proto string, port uint16) bool) []*Profile {
	type match struct {
		p           *Profile
		open, total int
		first       []Mapping // the open mappings of its first port
	}
	var found []match
	for _, p := range ps {
		m := match{p: p}
		for _, mp := range p.Mappings() {
			m.total++
			if !has(mp.Proto, mp.Port) {
				continue
			}
			m.open++
			if mp.Group == 0 && mp.Port == p.Ports[0].Port {
				m.first = append(m.first, mp)
			}
		}
		if len(m.first) > 0 {
			found = append(found, m)
		}
	}
	// Whole games before partial ones, then the game with more to show.
	better := func(a, b match) int {
		if af, bf := a.open*b.total, b.open*a.total; af != bf {
			return bf - af
		}
		return b.open - a.open
	}
	slices.SortStableFunc(found, better)
	var out []*Profile
	var kept []match
next:
	for _, m := range found {
		for _, k := range kept {
			if better(k, m) < 0 && sharesPort(k.first, m.first) {
				continue next
			}
		}
		kept = append(kept, m)
		out = append(out, m.p)
	}
	return out
}

func sharesPort(a, b []Mapping) bool {
	for _, x := range a {
		for _, y := range b {
			if x.Proto == y.Proto && x.Port == y.Port {
				return true
			}
		}
	}
	return false
}
