package store

import (
	"context"
	"database/sql"
)

// OfflineAlertSetting ist die für ein Gerät wirksame Einstellung der Offline/Online-Meldungen.
type OfflineAlertSetting struct {
	Enabled    bool   `json:"enabled"`
	Inherited  bool   `json:"inherited"`             // Wert ohne Geräte-Override (Richtlinie bzw. Standard)
	Source     string `json:"source"`                // device | policy | global
	PolicyID   string `json:"policy_id,omitempty"`   // gewinnende Richtlinie
	PolicyName string `json:"policy_name,omitempty"` //
}

// SetDeviceOfflineAlerts setzt den Geräte-Override ("" = wie Richtlinie, on, off).
func (s *Store) SetDeviceOfflineAlerts(ctx context.Context, id, mode string) error {
	return s.affect(s.db.ExecContext(ctx, s.rebind(`UPDATE devices SET offline_alerts=? WHERE id=?`), mode, id))
}

// DeviceOfflineAlerts liefert den eigenen Wert des Geräts ("" | on | off).
func (s *Store) DeviceOfflineAlerts(ctx context.Context, id string) (string, error) {
	var mode string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT offline_alerts FROM devices WHERE id=?`), id).Scan(&mode)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	return mode, err
}

// ResolveOfflineAlerts ermittelt, ob Offline/Online-Meldungen für ein Gerät gelten:
// Geräte-Override > gewinnende Richtlinie (Gerät > Standort > Client, nur on/off) >
// globaler Schalter alert_config.alert_offline.
func (s *Store) ResolveOfflineAlerts(ctx context.Context, deviceID string) (OfflineAlertSetting, error) {
	var out OfflineAlertSetting
	var siteID, clientID sql.NullString
	var devMode string
	if err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT d.site_id, s.client_id, d.offline_alerts FROM devices d LEFT JOIN sites s ON s.id=d.site_id WHERE d.id=?`),
		deviceID).Scan(&siteID, &clientID, &devMode); err != nil {
		return out, err
	}
	var polID, polName, polMode string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT p.id, p.name, p.offline_alerts
		FROM policy_assignments a JOIN policies p ON p.id = a.policy_id
		WHERE p.offline_alerts <> '' AND (
			(a.target_type='device' AND a.target_id=?) OR
			(a.target_type='site'   AND a.target_id=?) OR
			(a.target_type='client' AND a.target_id=?))
		ORDER BY CASE a.target_type WHEN 'device' THEN 0 WHEN 'site' THEN 1 ELSE 2 END, p.name
		LIMIT 1`), deviceID, siteID.String, clientID.String).Scan(&polID, &polName, &polMode)
	switch {
	case err == nil:
		out.Enabled = polMode == "on"
		out.Source = "policy"
		out.PolicyID, out.PolicyName = polID, polName
	case err == sql.ErrNoRows:
		cfg, err := s.GetAlertConfig(ctx)
		if err != nil {
			return out, err
		}
		out.Enabled = cfg.AlertOffline
		out.Source = "global"
	default:
		return out, err
	}
	out.Inherited = out.Enabled
	if devMode == "on" || devMode == "off" {
		out.Enabled = devMode == "on"
		out.Source = "device"
	}
	return out, nil
}
