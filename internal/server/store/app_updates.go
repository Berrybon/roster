package store

import (
	"context"
	"sort"
	"strings"

	"github.com/boonkerz/roster/internal/shared"
)

// AppUpdateGroup ist ein veraltetes Programm über alle Geräte (im Daten-Scope).
type AppUpdateGroup struct {
	Manager   string   `json:"manager"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Devices   int      `json:"devices"`
	Available []string `json:"available"` // verfügbare Versionen (meist eine)
}

// AppUpdateDevice ist ein Gerät mit einem veralteten Programm.
type AppUpdateDevice struct {
	DeviceID  string `json:"device_id"`
	Hostname  string `json:"hostname"`
	Manager   string `json:"manager"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Available string `json:"available"`
}

// replaceAppUpdates ersetzt die Programm-Updates eines Geräts (innerhalb UpdateInventory).
func (s *Store) replaceAppUpdates(ctx context.Context, ex cmdExecer, deviceID string, info *shared.OSUpdateInfo) error {
	if _, err := ex.ExecContext(ctx, s.rebind(`UPDATE devices SET apps_checked_at=? WHERE id=?`), info.CheckedAt.UTC(), deviceID); err != nil {
		return err
	}
	if _, err := ex.ExecContext(ctx, s.rebind(`DELETE FROM app_updates WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	for _, a := range info.Apps {
		if _, err := ex.ExecContext(ctx, s.rebind(`
			INSERT INTO app_updates (device_id, manager, app_id, name, version, available) VALUES (?, ?, ?, ?, ?, ?)`),
			deviceID, a.Manager, a.ID, a.Name, a.Version, a.Available); err != nil {
			return err
		}
	}
	return nil
}

// AppUpdateDevices liefert alle Geräte-Einträge (optional nur ein Programm), auf
// verwaltete, nicht widerrufene Geräte im Scope (allowed nil = alle) beschränkt.
func (s *Store) AppUpdateDevices(ctx context.Context, manager, appID, deviceID string, allowed map[string]bool) ([]AppUpdateDevice, error) {
	q := `SELECT d.id, d.hostname, COALESCE(d.site_id, ''), a.manager, a.app_id, a.name, a.version, a.available
		FROM app_updates a JOIN devices d ON d.id = a.device_id
		WHERE d.revoked = ? AND d.managed = ?`
	args := []any{false, true}
	if manager != "" {
		q += ` AND a.manager = ? AND a.app_id = ?`
		args = append(args, manager, appID)
	}
	if deviceID != "" {
		q += ` AND d.id = ?`
		args = append(args, deviceID)
	}
	q += ` ORDER BY LOWER(a.name), LOWER(d.hostname)`
	rows, err := s.db.QueryContext(ctx, s.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppUpdateDevice{}
	for rows.Next() {
		var d AppUpdateDevice
		var site string
		if err := rows.Scan(&d.DeviceID, &d.Hostname, &site, &d.Manager, &d.ID, &d.Name, &d.Version, &d.Available); err != nil {
			return nil, err
		}
		if allowed != nil && !allowed[site] {
			continue
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GroupAppUpdates fasst Geräte-Einträge je Programm zusammen (meiste Geräte zuerst).
func GroupAppUpdates(list []AppUpdateDevice) []AppUpdateGroup {
	idx := map[string]int{}
	out := []AppUpdateGroup{}
	for _, d := range list {
		k := d.Manager + "\x00" + d.ID
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, AppUpdateGroup{Manager: d.Manager, ID: d.ID, Name: d.Name})
		}
		g := &out[i]
		g.Devices++
		if !contains(g.Available, d.Available) {
			g.Available = append(g.Available, d.Available)
		}
	}
	sortGroups(out)
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func sortGroups(g []AppUpdateGroup) {
	sort.SliceStable(g, func(i, j int) bool {
		if g[i].Devices != g[j].Devices {
			return g[i].Devices > g[j].Devices
		}
		return strings.ToLower(g[i].Name) < strings.ToLower(g[j].Name)
	})
}

// MatchAppPattern prüft eine Komma-Liste von Mustern (* als Platzhalter, ohne
// Groß-/Kleinschreibung) gegen Paket-ID und Namen.
func MatchAppPattern(patterns []string, id, name string) bool {
	id, name = strings.ToLower(id), strings.ToLower(name)
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if globMatch(p, id) || globMatch(p, name) {
			return true
		}
	}
	return false
}

// globMatch: * passt auf beliebig viele Zeichen; ohne * muss das Muster ganz passen.
func globMatch(p, s string) bool {
	if !strings.Contains(p, "*") {
		return p == s
	}
	parts := strings.Split(p, "*")
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for i := 1; i < len(parts)-1; i++ {
		j := strings.Index(s, parts[i])
		if j < 0 {
			return false
		}
		s = s[j+len(parts[i]):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}
