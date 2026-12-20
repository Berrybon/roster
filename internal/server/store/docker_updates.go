package store

import (
	"context"

	"github.com/boonkerz/roster/internal/shared"
)

// DockerUpdateTarget ist ein Container, für dessen Image die Registry einen neueren Stand
// hat (Abgleich des Agents, docker_images.update_status = available).
type DockerUpdateTarget struct {
	DeviceID    string `json:"device_id"`
	Hostname    string `json:"hostname"`
	ContainerID string `json:"container_id"`
	Name        string `json:"name"`
	Image       string `json:"image"`
	Compose     string `json:"compose,omitempty"`
	State       string `json:"state"`
}

// DockerUpdateTargets liefert die Container mit Image-Update (optional eines Geräts), auf
// verwaltete, nicht widerrufene Geräte im Scope (allowed nil = alle) beschränkt. Ein Container
// gehört zu einem Image, wenn seine Image-Angabe dasselbe Image meint (shared.ImageRefMatches:
// „docker.io/library/postgres:18“ = „postgres:18“, fehlender Tag = latest).
func (s *Store) DockerUpdateTargets(ctx context.Context, deviceID string, allowed map[string]bool) ([]DockerUpdateTarget, error) {
	q := `SELECT d.id, d.hostname, COALESCE(d.site_id, ''), c.container_id, c.name, c.image, c.compose, c.state, i.repository, i.tag
		FROM docker_containers c
		JOIN devices d ON d.id = c.device_id
		JOIN docker_images i ON i.device_id = c.device_id AND i.update_status = 'available'
		WHERE d.revoked = ? AND d.managed = ?`
	args := []any{false, true}
	if deviceID != "" {
		q += ` AND d.id = ?`
		args = append(args, deviceID)
	}
	q += ` ORDER BY LOWER(d.hostname), c.name`
	rows, err := s.db.QueryContext(ctx, s.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DockerUpdateTarget{}
	seen := map[string]bool{} // ein Container passt höchstens einmal, doppelte Image-Zeilen abfangen
	for rows.Next() {
		var t DockerUpdateTarget
		var site, repo, tag string
		if err := rows.Scan(&t.DeviceID, &t.Hostname, &site, &t.ContainerID, &t.Name, &t.Image, &t.Compose, &t.State, &repo, &tag); err != nil {
			return nil, err
		}
		if !shared.ImageRefMatches(t.Image, repo, tag) {
			continue
		}
		if (allowed != nil && !allowed[site]) || seen[t.DeviceID+"/"+t.ContainerID] {
			continue
		}
		seen[t.DeviceID+"/"+t.ContainerID] = true
		out = append(out, t)
	}
	return out, rows.Err()
}
