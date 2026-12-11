package store

import (
	"context"
	"sort"

	"github.com/boonkerz/roster/internal/server/model"
)

// attachPolicies trägt in jedes Gerät die wirksamen Richtlinien ein (direkt, über den
// Standort oder den Kunden). Eine Abfrage für alle Geräte – Zuweisungen sind wenige.
func (s *Store) attachPolicies(ctx context.Context, devs []model.Device) error {
	if len(devs) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.target_type, a.target_id, p.id, p.name
		FROM policy_assignments a JOIN policies p ON p.id = a.policy_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type key struct{ typ, id string }
	byTarget := map[key][]model.DevicePolicy{}
	for rows.Next() {
		var typ, tid string
		var dp model.DevicePolicy
		if err := rows.Scan(&typ, &tid, &dp.ID, &dp.Name); err != nil {
			return err
		}
		dp.Via = typ
		byTarget[key{typ, tid}] = append(byTarget[key{typ, tid}], dp)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(byTarget) == 0 {
		return nil
	}
	for i := range devs {
		d := &devs[i]
		seen := map[string]bool{}
		var list []model.DevicePolicy
		add := func(k key) {
			for _, dp := range byTarget[k] {
				if !seen[dp.ID] { // die genaueste Zuweisung gewinnt: Gerät vor Standort vor Kunde
					seen[dp.ID] = true
					list = append(list, dp)
				}
			}
		}
		add(key{"device", d.ID})
		if d.SiteID != nil {
			add(key{"site", *d.SiteID})
		}
		if d.ClientID != "" {
			add(key{"client", d.ClientID})
		}
		sort.SliceStable(list, func(a, b int) bool { return list[a].Name < list[b].Name })
		d.Policies = list
	}
	return nil
}
