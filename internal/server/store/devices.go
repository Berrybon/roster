package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/shared"
)

// CreateDevice legt ein neu enrolltes Gerät an.
func (s *Store) CreateDevice(ctx context.Context, d *model.Device, agentTokenHash string) error {
	now := time.Now().UTC()
	if d.FirstSeen.IsZero() {
		d.FirstSeen = now
	}
	d.EnrolledAt = now
	var site any
	if d.SiteID != nil {
		site = *d.SiteID
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO devices (id, hostname, os, os_version, first_seen, enrolled_at, agent_token_hash, revoked, site_id, enroll_token_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		d.ID, d.Hostname, d.OS, d.OSVersion, d.FirstSeen, d.EnrolledAt, agentTokenHash, false, site, d.EnrollTokenID)
	return err
}

// DeviceByTokenHash findet ein nicht widerrufenes Gerät anhand des Agent-Token-Hashes.
func (s *Store) DeviceByTokenHash(ctx context.Context, tokenHash string) (*model.Device, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, hostname, os, os_version, revoked FROM devices
		WHERE agent_token_hash = ?`), tokenHash)
	var d model.Device
	err := row.Scan(&d.ID, &d.Hostname, &d.OS, &d.OSVersion, &d.Revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// UpdateInventory schreibt einen Inventar-Snapshot, ersetzt die Interfaces,
// aktualisiert die denormalisierten Kernfelder und setzt last_seen. Alles in einer Transaktion.
func (s *Store) UpdateInventory(ctx context.Context, deviceID string, inv shared.Inventory) error {
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	// Bisherige Agent-Version: Wechselt sie, kann sich auch die Software-Erfassung
	// geändert haben (z. B. 0.43.1 erfasst zusätzlich Store-Apps). Dieser Checkin gilt
	// dann als neue Baseline, statt dutzende „installiert"-Ereignisse zu erzeugen.
	var prevAgent string
	if err := tx.QueryRowContext(ctx, s.rebind(`SELECT agent_version FROM devices WHERE id = ?`), deviceID).Scan(&prevAgent); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	disksJSON, _ := json.Marshal(inv.Disks)
	physJSON, _ := json.Marshal(inv.PhysicalDisks)
	gpusJSON, _ := json.Marshal(inv.GPUs)
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE devices SET hardware=?, dns_servers=?, antivirus=? WHERE id=?`),
		jsonOrEmpty(inv.Hardware), join(inv.DNSServers), jsonOrEmpty(inv.Antivirus), deviceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE devices SET hostname=?, os=?, os_version=?, vendor=?, model=?, serial=?,
			cpu_model=?, cpu_cores=?, cpu_sockets=?, cpu_threads=?, memory_bytes=?, agent_version=?,
			public_ip=?, disks=?, physical_disks=?, gpus=?, logged_in_users=?, last_seen=?,
			auto_updates=?, kernel_running=?, kernel_installed=?, os_build=?, os_codename=?, os_edition=?,
			os_id=?, os_id_like=?, os_version_id=?, os_base_codename=?, reboot_pending=?, agent_update_error=?, domain_controller=?, agent_disabled=? WHERE id=?`),
		inv.Hostname, inv.OS, inv.OSVersion, inv.Vendor, inv.Model, inv.Serial,
		inv.CPUModel, inv.CPUCores, inv.CPUSockets, inv.CPUThreads, int64(inv.MemoryBytes), inv.AgentVersion,
		inv.PublicIP, string(disksJSON), string(physJSON), string(gpusJSON), join(inv.LoggedInUsers), now,
		inv.AutoUpdates, inv.KernelRunning, inv.KernelInstalled, inv.OSBuild, inv.OSCodename, inv.OSEdition,
		inv.OSID, inv.OSIDLike, inv.OSVersionID, inv.OSBaseCodename, inv.RebootPending, inv.AgentUpdateError, dcJSON(inv.DomainController), join(inv.AgentDisabled), deviceID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM interfaces WHERE device_id = ?`), deviceID); err != nil {
		return err
	}
	for _, iface := range inv.Interfaces {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO interfaces (device_id, name, mac, ipv4, ipv6, is_primary, speed_mbps) VALUES (?, ?, ?, ?, ?, ?, ?)`),
			deviceID, iface.Name, iface.MAC, join(iface.IPv4), join(iface.IPv6), iface.Primary, iface.SpeedMbps); err != nil {
			return err
		}
	}

	// Software-Änderungen protokollieren (Diff gegen den bisherigen Stand), dann
	// Software bei jedem Checkin vollständig ersetzen. Vorher deduplizieren: doppelte
	// Registry-Einträge mit gleichem Namen (aber unterschiedlicher Version) würden
	// sonst bei jedem Checkin ein Phantom-„aktualisiert" auslösen (Diff nach Name).
	software := dedupeSoftware(inv.Software)
	if prevAgent == "" || prevAgent == inv.AgentVersion {
		if err := s.recordSoftwareChanges(ctx, tx, deviceID, software, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM software WHERE device_id = ?`), deviceID); err != nil {
		return err
	}
	for _, sw := range software {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO software (device_id, name, version, publisher) VALUES (?, ?, ?, ?)`),
			deviceID, sw.Name, sw.Version, sw.Publisher); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM printers WHERE device_id = ?`), deviceID); err != nil {
		return err
	}
	for _, pr := range inv.Printers {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO printers (device_id, name, driver, port, is_default) VALUES (?, ?, ?, ?, ?)`),
			deviceID, pr.Name, pr.Driver, pr.Port, pr.Default); err != nil {
			return err
		}
	}

	// OS-Updates nur aktualisieren, wenn der Agent bereits einen Check geliefert hat.
	if inv.OSUpdates != nil {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			UPDATE devices SET updates_count=?, security_updates_count=?, updates_checked_at=? WHERE id=?`),
			inv.OSUpdates.Count, inv.OSUpdates.SecurityCount, inv.OSUpdates.CheckedAt.UTC(), deviceID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM os_updates WHERE device_id = ?`), deviceID); err != nil {
			return err
		}
		for _, it := range inv.OSUpdates.Items {
			sev := it.Severity
			if sev == "" {
				sev = "Other"
			}
			if _, err := tx.ExecContext(ctx, s.rebind(`
				INSERT INTO os_updates (device_id, package, severity, url, version, current_version, source, security, kind, phased)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
				deviceID, it.Name, sev, it.URL, it.Version, it.CurrentVersion, it.Source, it.Security, it.Kind, it.Phased); err != nil {
				return err
			}
		}
	}

	if inv.OSUpdates != nil && inv.OSUpdates.AppsChecked {
		if err := s.replaceAppUpdates(ctx, tx, deviceID, inv.OSUpdates); err != nil {
			return err
		}
	}

	// Inventar-Snapshot (Historie) höchstens ~1×/Tag pro Gerät anlegen – sonst würde
	// die Tabelle bei häufigem Check-in unbegrenzt wachsen. Die Live-Gerätedaten oben
	// werden bei JEDEM Check-in aktualisiert; hier geht es nur um die Verlaufskopie.
	var recent int
	qerr := tx.QueryRowContext(ctx, s.rebind(
		`SELECT 1 FROM inventory WHERE device_id=? AND collected_at >= ? LIMIT 1`),
		deviceID, now.Add(-24*time.Hour)).Scan(&recent)
	if qerr == sql.ErrNoRows {
		data, _ := json.Marshal(inv)
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO inventory (id, device_id, collected_at, data) VALUES (?, ?, ?, ?)`),
			newID(), deviceID, now, string(data)); err != nil {
			return err
		}
		// Historie je Gerät auf 90 Tage begrenzen.
		if _, err := tx.ExecContext(ctx, s.rebind(
			`DELETE FROM inventory WHERE device_id=? AND collected_at < ?`),
			deviceID, now.Add(-90*24*time.Hour)); err != nil {
			return err
		}
	} else if qerr != nil {
		return qerr
	}

	return tx.Commit()
}

// deviceCols/deviceFrom bilden die Auswahl inkl. Site-/Client-Namen (LEFT JOIN).
const deviceCols = `d.id, d.hostname, d.os, d.os_version, d.vendor, d.model, d.serial, d.cpu_model, d.cpu_cores,
	d.cpu_sockets, d.cpu_threads, d.public_ip,
	d.memory_bytes, d.agent_version, d.first_seen, d.last_seen, d.enrolled_at, d.revoked, d.logged_in_users,
	d.updates_count, d.updates_checked_at, d.notes, d.site_id, s.name, c.id, c.name,
	(SELECT COUNT(*) FROM check_results cr WHERE cr.device_id=d.id
		AND EXISTS (SELECT 1 FROM policy_checks pc WHERE pc.id=cr.check_id)),
	(SELECT COUNT(*) FROM check_results cr WHERE cr.device_id=d.id AND cr.status='failing'
		AND EXISTS (SELECT 1 FROM policy_checks pc WHERE pc.id=cr.check_id)),
	(SELECT COUNT(DISTINCT tr.task_id) FROM task_results tr WHERE tr.device_id=d.id
		AND EXISTS (SELECT 1 FROM policy_tasks pt WHERE pt.id=tr.task_id)),
	(SELECT COUNT(*) FROM task_results tr WHERE tr.device_id=d.id AND tr.exit_code <> 0
		AND EXISTS (SELECT 1 FROM policy_tasks pt WHERE pt.id=tr.task_id)
		AND tr.ran_at = (SELECT MAX(tr2.ran_at) FROM task_results tr2
			WHERE tr2.device_id=tr.device_id AND tr2.task_id=tr.task_id)),
	(SELECT COUNT(*) FROM vulnerabilities v WHERE v.device_id=d.id),
	(SELECT COUNT(*) FROM vulnerabilities v WHERE v.device_id=d.id AND v.fixed <> ''),
	d.managed, d.software_alerts, d.proxmox_version, d.proxmox_storages, d.security_updates_count,
	d.auto_updates, d.kernel_running, d.kernel_installed, d.os_build, d.os_codename, d.os_edition,
	d.os_id, d.os_id_like, d.os_version_id, d.os_base_codename, d.reboot_pending, d.agent_update_error, d.domain_controller, d.agent_disabled,
	(SELECT e.status FROM device_eol e WHERE e.device_id=d.id AND e.kind='os'),
	(SELECT e.eol_date FROM device_eol e WHERE e.device_id=d.id AND e.kind='os'),
	(SELECT COUNT(*) FROM fim_events f WHERE f.device_id=d.id AND f.acknowledged=FALSE),
	(SELECT COUNT(*) FROM security_incidents i WHERE i.device_id=d.id AND i.status='open'),
	d.compliance_score, d.compliance_checked_at,
	(SELECT l.asset_tag FROM device_lifecycle l WHERE l.device_id=d.id),
	(SELECT l.warranty_end FROM device_lifecycle l WHERE l.device_id=d.id)`

const deviceFrom = ` FROM devices d
	LEFT JOIN sites s ON s.id = d.site_id
	LEFT JOIN clients c ON c.id = s.client_id`

// ListDevices liefert alle Geräte inkl. Interfaces (für die Übersicht).
// ListDevices liefert alle Geräte. allowed begrenzt (falls nicht nil) auf die
// angegebenen Standort-IDs (Daten-Scope); nil = unbeschränkt, leere Map = keine.
func (s *Store) ListDevices(ctx context.Context, allowed map[string]bool) ([]model.Device, error) {
	query := `SELECT ` + deviceCols + deviceFrom
	var args []any
	if allowed != nil {
		if len(allowed) == 0 {
			return []model.Device{}, nil
		}
		ids := make([]string, 0, len(allowed))
		for id := range allowed {
			ids = append(ids, id)
		}
		marks, a := placeholders(ids)
		query += ` WHERE d.site_id IN (` + marks + `)`
		args = a
	}
	query += ` ORDER BY d.hostname`
	rows, err := s.db.QueryContext(ctx, s.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachPolicies(ctx, out); err != nil {
		return nil, err
	}
	if err := s.attachTodoCounts(ctx, out); err != nil {
		return nil, err
	}
	for i := range out {
		ifaces, err := s.interfacesFor(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Interfaces = ifaces
		if out[i].Temperatures, err = s.TemperaturesFor(ctx, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].Fans, err = s.FansFor(ctx, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].ProxmoxVersion != "" { // Gäste nur für PVE-Hosts (Taskleisten-App klappt sie auf)
			if out[i].ProxmoxGuests, err = s.ProxmoxGuestsFor(ctx, out[i].ID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// searchWhere durchsucht Stammdaten, Software, Schnittstellen und Custom-Field-Werte.
const searchWhere = ` WHERE lower(d.hostname) LIKE ? OR lower(d.os) LIKE ? OR lower(d.os_version) LIKE ?
	OR lower(d.vendor) LIKE ? OR lower(d.model) LIKE ? OR lower(d.serial) LIKE ?
	OR lower(d.public_ip) LIKE ? OR lower(d.logged_in_users) LIKE ? OR lower(d.notes) LIKE ?
	OR EXISTS (SELECT 1 FROM software sw WHERE sw.device_id=d.id AND (lower(sw.name) LIKE ? OR lower(sw.publisher) LIKE ?))
	OR EXISTS (SELECT 1 FROM interfaces i WHERE i.device_id=d.id AND (lower(i.ipv4) LIKE ? OR lower(i.mac) LIKE ?))
	OR EXISTS (SELECT 1 FROM custom_field_values cv WHERE cv.entity_id=d.id AND lower(cv.value) LIKE ?)
	OR EXISTS (SELECT 1 FROM device_lifecycle l WHERE l.device_id=d.id AND (lower(l.asset_tag) LIKE ? OR lower(l.supplier) LIKE ? OR lower(l.order_ref) LIKE ?))`

// SearchDevices liefert Geräte, die den Suchbegriff irgendwo treffen (Hostname,
// OS, Hersteller/Modell/Seriennr., IP/MAC, installierte Software, Custom Fields).
func (s *Store) SearchDevices(ctx context.Context, q string) ([]model.Device, error) {
	pat := "%" + strings.ToLower(q) + "%"
	args := make([]any, strings.Count(searchWhere, "?"))
	for i := range args {
		args[i] = pat
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT `+deviceCols+deviceFrom+searchWhere+` ORDER BY d.hostname`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachPolicies(ctx, out); err != nil {
		return nil, err
	}
	if err := s.attachTodoCounts(ctx, out); err != nil {
		return nil, err
	}
	for i := range out {
		ifaces, err := s.interfacesFor(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Interfaces = ifaces
		if out[i].Temperatures, err = s.TemperaturesFor(ctx, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].Fans, err = s.FansFor(ctx, out[i].ID); err != nil {
			return nil, err
		}
		if out[i].ProxmoxVersion != "" { // Gäste nur für PVE-Hosts (Taskleisten-App klappt sie auf)
			if out[i].ProxmoxGuests, err = s.ProxmoxGuestsFor(ctx, out[i].ID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// GetDevice lädt ein Gerät inkl. Interfaces und Gruppen.
func (s *Store) GetDevice(ctx context.Context, id string) (*model.Device, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`SELECT `+deviceCols+deviceFrom+` WHERE d.id = ?`), id)
	d, err := scanDevice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if d.Interfaces, err = s.interfacesFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Groups, err = s.groupsForDevice(ctx, id); err != nil {
		return nil, err
	}
	if d.Software, err = s.softwareFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Printers, err = s.printersFor(ctx, id); err != nil {
		return nil, err
	}
	if d.AvailableUpdates, err = s.updatesFor(ctx, id); err != nil {
		return nil, err
	}
	if d.CheckResults, err = s.CheckResultsFor(ctx, id); err != nil {
		return nil, err
	}
	if d.TaskResults, err = s.LatestTaskResultsFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Commands, err = s.CommandsFor(ctx, id, 20); err != nil {
		return nil, err
	}
	if d.ListenPorts, err = s.ListenPortsFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Repos, err = s.PackageReposFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Containers, err = s.DockerContainersFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Images, err = s.DockerImagesFor(ctx, id); err != nil {
		return nil, err
	}
	if len(d.Images) > 0 {
		if d.ImageScans, err = s.ImageScansFor(ctx, id); err != nil {
			return nil, err
		}
	}
	if len(d.Containers) > 0 {
		if d.Databases, err = s.DockerDBsFor(ctx, id); err != nil {
			return nil, err
		}
	}
	if d.Temperatures, err = s.TemperaturesFor(ctx, id); err != nil {
		return nil, err
	}
	if d.Fans, err = s.FansFor(ctx, id); err != nil {
		return nil, err
	}
	if d.ProxmoxVersion != "" {
		if d.ProxmoxGuests, err = s.ProxmoxGuestsFor(ctx, id); err != nil {
			return nil, err
		}
	}
	// Anzahl wirksamer Checks/Tasks (für die Statusmeldung "zugewiesen vs. ausgewertet").
	{
		one := []model.Device{*d}
		if err := s.attachPolicies(ctx, one); err != nil {
			return nil, err
		}
		if err := s.attachTodoCounts(ctx, one); err != nil {
			return nil, err
		}
		d.Policies, d.TodosOpen = one[0].Policies, one[0].TodosOpen
	}
	if bundle, err := s.EffectivePolicy(ctx, id); err == nil && bundle != nil {
		d.AssignedChecks = len(bundle.Checks)
		d.AssignedTasks = len(bundle.Tasks)
	}
	// Datenträger/GPUs aus den JSON-Spalten lesen.
	var disksJSON, physJSON, gpusJSON, hwJSON, dns, avJSON string
	if err := s.db.QueryRowContext(ctx, s.rebind(`SELECT disks, physical_disks, gpus, hardware, dns_servers, antivirus FROM devices WHERE id=?`), id).
		Scan(&disksJSON, &physJSON, &gpusJSON, &hwJSON, &dns, &avJSON); err == nil {
		_ = json.Unmarshal([]byte(emptyToNull(disksJSON)), &d.Disks)
		_ = json.Unmarshal([]byte(emptyToNull(physJSON)), &d.PhysicalDisks)
		_ = json.Unmarshal([]byte(emptyToNull(gpusJSON)), &d.GPUs)
		_ = json.Unmarshal([]byte(emptyToNull(hwJSON)), &d.Hardware)
		_ = json.Unmarshal([]byte(emptyToNull(avJSON)), &d.Antivirus)
		if dns != "" {
			d.DNSServers = strings.Split(dns, ",")
		}
	}
	return d, nil
}

// emptyToNull macht aus einem leeren String ein "null", damit json.Unmarshal nicht fehlschlägt.
func emptyToNull(s string) string {
	if s == "" {
		return "null"
	}
	return s
}

func (s *Store) updatesFor(ctx context.Context, deviceID string) ([]model.UpdateItem, error) {
	// Kritische/Wichtige zuerst, dann nach Name; Genehmigungsstatus per LEFT JOIN.
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT u.package, u.severity, u.url, CASE WHEN a.name IS NULL THEN 0 ELSE 1 END,
			u.version, u.current_version, u.source, u.security, u.kind, u.phased
		FROM os_updates u
		LEFT JOIN patch_approvals a ON a.device_id = u.device_id AND a.name = u.package
		WHERE u.device_id = ?
		ORDER BY CASE WHEN u.security THEN 0 ELSE 1 END,
			CASE u.severity WHEN 'Critical' THEN 0 WHEN 'Important' THEN 1 ELSE 2 END, u.package`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.UpdateItem
	for rows.Next() {
		var it model.UpdateItem
		var approved int
		if err := rows.Scan(&it.Name, &it.Severity, &it.URL, &approved, &it.Version, &it.CurrentVersion, &it.Source, &it.Security, &it.Kind, &it.Phased); err != nil {
			return nil, err
		}
		it.Approved = approved == 1
		out = append(out, it)
	}
	return out, rows.Err()
}

// ApprovePatch genehmigt einen Patch (idempotent) bzw. hebt die Genehmigung auf.
func (s *Store) ApprovePatch(ctx context.Context, deviceID, name string, approved bool) error {
	if !approved {
		_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM patch_approvals WHERE device_id=? AND name=?`), deviceID, name)
		return err
	}
	// Upsert ohne ON CONFLICT (portabel).
	var n int
	_ = s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM patch_approvals WHERE device_id=? AND name=?`), deviceID, name).Scan(&n)
	if n > 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`INSERT INTO patch_approvals (device_id, name) VALUES (?, ?)`), deviceID, name)
	return err
}

// ApprovedPatches liefert die genehmigten Patches, die aktuell auch ausstehend sind.
func (s *Store) ApprovedPatches(ctx context.Context, deviceID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT u.package FROM os_updates u
		JOIN patch_approvals a ON a.device_id = u.device_id AND a.name = u.package
		WHERE u.device_id = ?`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// DeviceSoftware liefert die installierte Software eines Geräts (für den CVE-Scan).
func (s *Store) DeviceSoftware(ctx context.Context, deviceID string) ([]model.SoftwarePackage, error) {
	return s.softwareFor(ctx, deviceID)
}

func (s *Store) softwareFor(ctx context.Context, deviceID string) ([]model.SoftwarePackage, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT name, version, publisher FROM software WHERE device_id = ? ORDER BY name`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SoftwarePackage
	for rows.Next() {
		var sw model.SoftwarePackage
		if err := rows.Scan(&sw.Name, &sw.Version, &sw.Publisher); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

// recordSoftwareChanges vergleicht die neue Softwareliste mit dem gespeicherten
// Stand und schreibt added/removed/updated-Ereignisse. Übersprungen wird, wenn es
// noch keinen Stand gibt (Erstinventar = Baseline) oder die neue Liste leer ist
// (vermutlich Sammel-Aussetzer – kein Massen-„entfernt").
// dedupeSoftware entfernt Einträge mit gleichem Namen deterministisch (behält die
// lexikografisch größte Version) und sortiert nach Namen. So bleibt die Menge über
// Check-ins stabil, auch wenn der Agent doppelte/umsortierte Registry-Einträge liefert.
func dedupeSoftware(sw []shared.SoftwarePackage) []shared.SoftwarePackage {
	best := make(map[string]shared.SoftwarePackage, len(sw))
	for _, p := range sw {
		if cur, ok := best[p.Name]; !ok || p.Version > cur.Version {
			best[p.Name] = p
		}
	}
	out := make([]shared.SoftwarePackage, 0, len(best))
	for _, p := range best {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Store) recordSoftwareChanges(ctx context.Context, tx *sql.Tx, deviceID string, newSW []shared.SoftwarePackage, now time.Time) error {
	if len(newSW) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, s.rebind(`SELECT name, version FROM software WHERE device_id = ?`), deviceID)
	if err != nil {
		return err
	}
	old := map[string]string{}
	for rows.Next() {
		var name, ver string
		if err := rows.Scan(&name, &ver); err != nil {
			rows.Close()
			return err
		}
		old[name] = ver
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(old) == 0 {
		return nil // Baseline – kein Massen-„installiert"
	}
	add := func(change, name, version, oldVersion string) error {
		_, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO software_events (id, device_id, change, name, version, old_version, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`),
			newID(), deviceID, change, name, version, oldVersion, now)
		return err
	}
	seen := map[string]bool{}
	for _, sw := range newSW {
		seen[sw.Name] = true
		prev, ok := old[sw.Name]
		if !ok {
			if err := add("added", sw.Name, sw.Version, ""); err != nil {
				return err
			}
		} else if prev != sw.Version {
			if err := add("updated", sw.Name, sw.Version, prev); err != nil {
				return err
			}
		}
	}
	for name, ver := range old {
		if !seen[name] {
			if err := add("removed", name, ver, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// SoftwareEventsSince liefert die Software-Änderungen eines Geräts ab einem Zeitpunkt
// (für Alerting direkt nach einem Checkin).
func (s *Store) SoftwareEventsSince(ctx context.Context, deviceID string, since time.Time) ([]model.SoftwareEvent, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, change, name, version, old_version, created_at
		FROM software_events WHERE device_id=? AND created_at >= ? ORDER BY created_at DESC`), deviceID, since.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SoftwareEvent
	for rows.Next() {
		ev := model.SoftwareEvent{DeviceID: deviceID}
		if err := rows.Scan(&ev.ID, &ev.Change, &ev.Name, &ev.Version, &ev.OldVersion, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// SoftwareEventsFor liefert die letzten Software-Änderungen eines Geräts.
func (s *Store) SoftwareEventsFor(ctx context.Context, deviceID string, limit int) ([]model.SoftwareEvent, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, change, name, version, old_version, created_at
		FROM software_events WHERE device_id = ? ORDER BY created_at DESC LIMIT ?`), deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.SoftwareEvent
	for rows.Next() {
		ev := model.SoftwareEvent{DeviceID: deviceID}
		if err := rows.Scan(&ev.ID, &ev.Change, &ev.Name, &ev.Version, &ev.OldVersion, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) printersFor(ctx context.Context, deviceID string) ([]model.Printer, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT name, driver, port, is_default FROM printers WHERE device_id = ? ORDER BY name`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Printer
	for rows.Next() {
		var pr model.Printer
		if err := rows.Scan(&pr.Name, &pr.Driver, &pr.Port, &pr.Default); err != nil {
			return nil, err
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

// SetDeviceNotes speichert die Freitext-Notizen eines Geräts.
func (s *Store) SetDeviceNotes(ctx context.Context, id, notes string) error {
	return s.affect(s.db.ExecContext(ctx, s.rebind(`UPDATE devices SET notes=? WHERE id=?`), notes, id))
}

// DeleteDevice entfernt ein Gerät vollständig.
func (s *Store) DeleteDevice(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM devices WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	forgetBoot(id)
	return nil
}

// InventorySnapshot ist ein historischer Inventar-Stand (rohes JSON).
type InventorySnapshot struct {
	ID          string          `json:"id"`
	CollectedAt time.Time       `json:"collected_at"`
	Data        json.RawMessage `json:"data"`
}

// InventoryHistory liefert die letzten n Inventar-Snapshots eines Geräts (neueste zuerst).
func (s *Store) InventoryHistory(ctx context.Context, deviceID string, limit int) ([]InventorySnapshot, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, collected_at, data FROM inventory
		WHERE device_id = ? ORDER BY collected_at DESC LIMIT ?`), deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InventorySnapshot
	for rows.Next() {
		var snap InventorySnapshot
		var data string
		if err := rows.Scan(&snap.ID, &snap.CollectedAt, &data); err != nil {
			return nil, err
		}
		snap.Data = json.RawMessage(data)
		out = append(out, snap)
	}
	return out, rows.Err()
}

// FailingChecksByDevice liefert je Gerät die gerade fehlschlagenden Policy-Checks
// (eine Abfrage für die ganze Liste; nur failing-Zeilen, daher klein).
func (s *Store) FailingChecksByDevice(ctx context.Context) (map[string][]model.FailingCheck, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT cr.device_id, pc.id, pc.name, pc.type
		FROM check_results cr JOIN policy_checks pc ON pc.id=cr.check_id
		WHERE cr.status='failing' ORDER BY pc.name`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]model.FailingCheck{}
	for rows.Next() {
		var dev string
		var fc model.FailingCheck
		if err := rows.Scan(&dev, &fc.ID, &fc.Name, &fc.Type); err != nil {
			return nil, err
		}
		out[dev] = append(out[dev], fc)
	}
	return out, rows.Err()
}

// ManagedDeviceIDs filtert eine Liste von Geräte-IDs auf verwaltete, nicht
// widerrufene Geräte – bei gesetztem allowed zusätzlich auf erlaubte Standorte
// (Daten-Scope; nil = unbeschränkt). Unbekannte IDs fallen stillschweigend weg.
func (s *Store) ManagedDeviceIDs(ctx context.Context, ids []string, allowed map[string]bool) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	marks, args := placeholders(ids)
	rows, err := s.db.QueryContext(ctx, s.rebind(
		`SELECT id, site_id FROM devices WHERE id IN (`+marks+`) AND revoked=FALSE AND managed=TRUE`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		var site sql.NullString
		if err := rows.Scan(&id, &site); err != nil {
			return nil, err
		}
		if allowed != nil && !(site.Valid && allowed[site.String]) {
			continue
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DevicesForTarget liefert die IDs aller (nicht widerrufenen) Geräte eines Ziels
// für Sammelaktionen: device | site | client | group | all.
func (s *Store) DevicesForTarget(ctx context.Context, targetType, targetID string, offlineCutoff time.Time) ([]string, error) {
	var query string
	var args []any
	// Nicht verwaltete Geräte (ohne Agent) sind nie Ziel einer Sammelaktion.
	switch targetType {
	case "device":
		query, args = `SELECT id FROM devices WHERE id=? AND revoked=FALSE AND managed=TRUE`, []any{targetID}
	case "site":
		query, args = `SELECT id FROM devices WHERE site_id=? AND revoked=FALSE AND managed=TRUE`, []any{targetID}
	case "client":
		query, args = `SELECT d.id FROM devices d JOIN sites s ON s.id=d.site_id WHERE s.client_id=? AND d.revoked=FALSE AND d.managed=TRUE`, []any{targetID}
	case "group":
		// Smart Group (Regel gesetzt) -> dynamisch auflösen; sonst statische Zuordnung.
		var rule string
		if err := s.db.QueryRowContext(ctx, s.rebind(`SELECT rule FROM groups WHERE id=?`), targetID).Scan(&rule); err != nil {
			return nil, err
		}
		if where, wargs, ok := smartWhere(rule, offlineCutoff); ok {
			query = `SELECT d.id FROM devices d WHERE d.revoked=FALSE AND d.managed=TRUE AND ` + where
			args = wargs
		} else {
			query, args = `SELECT dg.device_id FROM device_groups dg JOIN devices d ON d.id=dg.device_id WHERE dg.group_id=? AND d.revoked=FALSE AND d.managed=TRUE`, []any{targetID}
		}
	case "all":
		query, args = `SELECT id FROM devices WHERE revoked=FALSE AND managed=TRUE`, nil
	default:
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// OnlineNeighborInSite liefert die ID eines online (last_seen >= cutoff), nicht
// widerrufenen Geräts im selben Standort – zum Senden eines WoL-Pakets an ein
// offlines Gerät im selben Netz. ErrNotFound, wenn keins verfügbar ist.
func (s *Store) OnlineNeighborInSite(ctx context.Context, siteID, excludeID string, cutoff time.Time) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id FROM devices
		WHERE site_id=? AND id<>? AND revoked=FALSE AND last_seen IS NOT NULL AND last_seen >= ?
		ORDER BY last_seen DESC LIMIT 1`), siteID, excludeID, cutoff.UTC()).Scan(&id)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	return id, err
}

// RevokeDevice sperrt das Agent-Token eines Geräts (Agent kann sich nicht mehr melden).
func (s *Store) RevokeDevice(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices SET revoked = ?, agent_token_hash = '' WHERE id = ?`), true, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) interfacesFor(ctx context.Context, deviceID string) ([]model.Interface, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT name, mac, ipv4, ipv6, is_primary, speed_mbps FROM interfaces WHERE device_id = ? ORDER BY is_primary DESC, name`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Interface
	for rows.Next() {
		var iface model.Interface
		if err := rows.Scan(&iface.Name, &iface.MAC, &iface.IPv4, &iface.IPv6, &iface.Primary, &iface.SpeedMbps); err != nil {
			return nil, err
		}
		out = append(out, iface)
	}
	return out, rows.Err()
}

// ReplaceListenPorts ersetzt die lauschenden Sockets eines Geräts (Momentaufnahme
// je Checkin). Leere Liste löscht die bisherigen Einträge.
func (s *Store) ReplaceListenPorts(ctx context.Context, deviceID string, ports []shared.ListenPort) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM listen_ports WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, p := range ports {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO listen_ports (device_id, proto, address, port, process, pid, public, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`),
			deviceID, p.Proto, p.Address, p.Port, p.Process, p.PID, p.Public, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListenPortsFor liefert die lauschenden Sockets eines Geräts (öffentliche zuerst),
// angereichert um das Ergebnis des Außen-Checks (LEFT JOIN auf external_ports).
func (s *Store) ListenPortsFor(ctx context.Context, deviceID string) ([]model.ListenPort, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT lp.proto, lp.address, lp.port, lp.process, lp.pid, lp.public, ep.reachable
		FROM listen_ports lp
		LEFT JOIN external_ports ep ON ep.device_id = lp.device_id AND ep.port = lp.port
		WHERE lp.device_id=? ORDER BY lp.public DESC, lp.port, lp.proto`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ListenPort
	for rows.Next() {
		var p model.ListenPort
		var reachable sql.NullBool
		if err := rows.Scan(&p.Proto, &p.Address, &p.Port, &p.Process, &p.PID, &p.Public, &reachable); err != nil {
			return nil, err
		}
		if reachable.Valid {
			p.ExtChecked = true
			p.ExtReachable = reachable.Bool
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReplaceDockerContainers ersetzt die Container-Momentaufnahme eines Geräts.
func (s *Store) ReplaceDockerContainers(ctx context.Context, deviceID string, containers []shared.DockerContainer) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM docker_containers WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, c := range containers {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO docker_containers (device_id, container_id, name, image, state, status, ports, compose, created, health, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			deviceID, c.ContainerID, c.Name, c.Image, c.State, c.Status, c.Ports, c.Compose, c.Created, c.Health, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DockerContainersFor liefert die Container eines Geräts (laufende zuerst, dann Name).
func (s *Store) DockerContainersFor(ctx context.Context, deviceID string) ([]model.DockerContainer, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT container_id, name, image, state, status, ports, compose, created, health
		FROM docker_containers WHERE device_id=?
		ORDER BY CASE WHEN state='running' THEN 0 ELSE 1 END, name`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DockerContainer
	for rows.Next() {
		var c model.DockerContainer
		if err := rows.Scan(&c.ContainerID, &c.Name, &c.Image, &c.State, &c.Status, &c.Ports, &c.Compose, &c.Created, &c.Health); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ReplaceTemperatures ersetzt die Sensor-Momentaufnahme eines Geräts.
func (s *Store) ReplaceTemperatures(ctx context.Context, deviceID string, temps []shared.Temperature) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM temperatures WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i, t := range temps {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO temperatures (device_id, pos, sensor, label, class, celsius, high, critical, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			deviceID, i, t.Sensor, t.Label, t.Class, t.Celsius, t.High, t.Critical, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// TemperaturesFor liefert die Sensoren eines Geräts in gemeldeter Reihenfolge.
func (s *Store) TemperaturesFor(ctx context.Context, deviceID string) ([]model.Temperature, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT sensor, label, class, celsius, high, critical
		FROM temperatures WHERE device_id=? ORDER BY pos`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Temperature
	for rows.Next() {
		var t model.Temperature
		if err := rows.Scan(&t.Sensor, &t.Label, &t.Class, &t.Celsius, &t.High, &t.Critical); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ReplaceFans ersetzt die Lüfter-Momentaufnahme eines Geräts.
func (s *Store) ReplaceFans(ctx context.Context, deviceID string, fans []shared.Fan) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM fans WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i, f := range fans {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO fans (device_id, pos, sensor, label, rpm, min_rpm, max_rpm, percent, alarm, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			deviceID, i, f.Sensor, f.Label, f.RPM, f.Min, f.Max, f.Percent, f.Alarm, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// FansFor liefert die Lüfter eines Geräts in gemeldeter Reihenfolge.
func (s *Store) FansFor(ctx context.Context, deviceID string) ([]model.Fan, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT sensor, label, rpm, min_rpm, max_rpm, percent, alarm
		FROM fans WHERE device_id=? ORDER BY pos`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Fan
	for rows.Next() {
		var f model.Fan
		var pct sql.NullInt64
		if err := rows.Scan(&f.Sensor, &f.Label, &f.RPM, &f.Min, &f.Max, &pct, &f.Alarm); err != nil {
			return nil, err
		}
		if pct.Valid {
			v := int(pct.Int64)
			f.Percent = &v
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ReplaceProxmox ersetzt den Proxmox-Stand eines Geräts. info == nil heißt: kein
// PVE-Host (mehr) – Version und Gäste werden dann geleert.
func (s *Store) ReplaceProxmox(ctx context.Context, deviceID string, info *shared.ProxmoxInfo) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	version := ""
	if info != nil {
		version = info.Version
		if version == "" {
			version = "unbekannt" // PVE erkannt, Version nicht lesbar – trotzdem als Host kennzeichnen
		}
	}
	storagesJSON := ""
	if info != nil && len(info.Storages) > 0 {
		if raw, err := json.Marshal(info.Storages); err == nil {
			storagesJSON = string(raw)
		}
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE devices SET proxmox_version=?, proxmox_storages=? WHERE id=?`),
		version, storagesJSON, deviceID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM proxmox_guests WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	if info != nil {
		now := time.Now().UTC()
		for _, g := range info.Guests {
			if _, err := tx.ExecContext(ctx, s.rebind(`
				INSERT INTO proxmox_guests (device_id, node, vmid, type, name, status, template, cpus, cpu, mem, maxmem, maxdisk, uptime,
					backup_at, backup_size, backup_storage, backup_count, backup_task_status, backup_task_at, backup_task_msg, backup_job,
					replicated_at, replication_label, backup_changed_bytes, backup_changed_pct, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
				deviceID, g.Node, g.VMID, g.Type, g.Name, g.Status, g.Template, g.CPUs, g.CPU,
				int64(g.Mem), int64(g.MaxMem), int64(g.MaxDisk), int64(g.Uptime),
				utcPtr(g.BackupAt), int64(g.BackupSize), g.BackupStorage, g.BackupCount,
				g.BackupTaskStatus, utcPtr(g.BackupTaskAt), g.BackupTaskMsg, g.BackupJob,
				utcPtr(g.ReplicatedAt), g.ReplicationLabel, int64(g.BackupChangedBytes), g.BackupChangedPct, now); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// utcPtr legt Zeiten vom Agent in UTC ab: Der SQLite-Treiber speichert eine Zeit mit fester,
// unbenannter Zone als „+0100 +0100“ und kann sie dann nicht mehr einlesen (Geräteliste: interner Fehler).
func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// ProxmoxGuestsFor liefert die Proxmox-Gäste eines Geräts, nach VMID sortiert.
func (s *Store) ProxmoxGuestsFor(ctx context.Context, deviceID string) ([]model.ProxmoxGuest, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT node, vmid, type, name, status, template, cpus, cpu, mem, maxmem, maxdisk, uptime,
			backup_at, backup_size, backup_storage, backup_count, backup_task_status, backup_task_at, backup_task_msg, backup_job,
			replicated_at, replication_label, backup_changed_bytes, backup_changed_pct
		FROM proxmox_guests WHERE device_id=? ORDER BY vmid`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ProxmoxGuest
	for rows.Next() {
		var g model.ProxmoxGuest
		var backupAt, taskAt, replicatedAt sql.NullTime
		var job sql.NullBool
		var changedPct sql.NullFloat64
		if err := rows.Scan(&g.Node, &g.VMID, &g.Type, &g.Name, &g.Status, &g.Template, &g.CPUs, &g.CPU,
			&g.Mem, &g.MaxMem, &g.MaxDisk, &g.Uptime,
			&backupAt, &g.BackupSize, &g.BackupStorage, &g.BackupCount, &g.BackupTaskStatus, &taskAt, &g.BackupTaskMsg, &job,
			&replicatedAt, &g.ReplicationLabel, &g.BackupChangedBytes, &changedPct); err != nil {
			return nil, err
		}
		if changedPct.Valid {
			v := changedPct.Float64
			g.BackupChangedPct = &v
		}
		if backupAt.Valid {
			t := backupAt.Time
			g.BackupAt = &t
		}
		if taskAt.Valid {
			t := taskAt.Time
			g.BackupTaskAt = &t
		}
		if job.Valid {
			v := job.Bool
			g.BackupJob = &v
		}
		if replicatedAt.Valid {
			t := replicatedAt.Time
			g.ReplicatedAt = &t
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ReplaceDockerImages ersetzt die Image-Momentaufnahme eines Geräts.
func (s *Store) ReplaceDockerImages(ctx context.Context, deviceID string, images []shared.DockerImage) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM docker_images WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, im := range images {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO docker_images (device_id, repository, tag, image_id, size, created, created_at, updated_at, update_status, update_error, update_checked)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			deviceID, im.Repository, im.Tag, im.ImageID, im.Size, im.Created, im.CreatedAt, now, im.Update, im.UpdateError, im.UpdateChecked); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DockerImagesFor liefert die lokalen Images eines Geräts.
func (s *Store) DockerImagesFor(ctx context.Context, deviceID string) ([]model.DockerImage, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT repository, tag, image_id, size, created, created_at, update_status, update_error, update_checked
		FROM docker_images WHERE device_id=? ORDER BY repository, tag`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DockerImage
	for rows.Next() {
		var im model.DockerImage
		if err := rows.Scan(&im.Repository, &im.Tag, &im.ImageID, &im.Size, &im.Created, &im.CreatedAt, &im.Update, &im.UpdateError, &im.UpdateChecked); err != nil {
			return nil, err
		}
		out = append(out, im)
	}
	return out, rows.Err()
}

// ExternalPortResult ist ein Außen-Check-Ergebnis für einen Port.
type ExternalPortResult struct {
	Port      int
	Reachable bool
}

// SaveExternalPortResults ersetzt die Außen-Check-Ergebnisse eines Geräts.
func (s *Store) SaveExternalPortResults(ctx context.Context, deviceID string, results []ExternalPortResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, s.rebind(`DELETE FROM external_ports WHERE device_id=?`), deviceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, r := range results {
		if _, err := tx.ExecContext(ctx, s.rebind(`
			INSERT INTO external_ports (device_id, port, reachable, checked_at) VALUES (?, ?, ?, ?)`),
			deviceID, r.Port, r.Reachable, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanDevice(row scanner) (*model.Device, error) {
	var d model.Device
	var lastSeen, updatesCheckedAt sql.NullTime
	var mem int64
	var users string
	var updatesCount, securityCount sql.NullInt64
	var siteID, siteName, clientID, clientName, eolStatus sql.NullString
	var eolDate, compAt, warrantyEnd sql.NullTime
	var compScore sql.NullInt64
	var assetTag sql.NullString
	var proxmoxStorages, dcRaw, agentDisabled string
	err := row.Scan(&d.ID, &d.Hostname, &d.OS, &d.OSVersion, &d.Vendor, &d.Model, &d.Serial,
		&d.CPUModel, &d.CPUCores, &d.CPUSockets, &d.CPUThreads, &d.PublicIP,
		&mem, &d.AgentVersion, &d.FirstSeen, &lastSeen, &d.EnrolledAt, &d.Revoked, &users,
		&updatesCount, &updatesCheckedAt, &d.Notes, &siteID, &siteName, &clientID, &clientName,
		&d.ChecksTotal, &d.ChecksFailing, &d.TasksTotal, &d.TasksFailing, &d.VulnCount, &d.VulnFixableCount, &d.Managed, &d.SoftwareAlerts,
		&d.ProxmoxVersion, &proxmoxStorages, &securityCount,
		&d.AutoUpdates, &d.KernelRunning, &d.KernelInstalled, &d.OSBuild, &d.OSCodename, &d.OSEdition,
		&d.OSID, &d.OSIDLike, &d.OSVersionID, &d.OSBaseCodename, &d.RebootPending, &d.AgentUpdateError, &dcRaw, &agentDisabled,
		&eolStatus, &eolDate, &d.FIMOpen, &d.IncidentsOpen, &compScore, &compAt, &assetTag, &warrantyEnd)
	if err != nil {
		return nil, err
	}
	d.AssetTag = assetTag.String
	if warrantyEnd.Valid {
		t := warrantyEnd.Time.UTC()
		d.WarrantyEnd = &t
	}
	if compScore.Valid {
		n := int(compScore.Int64)
		d.ComplianceScore = &n
	}
	if compAt.Valid {
		t := compAt.Time
		d.ComplianceCheckedAt = &t
	}
	d.EOLStatus = eolStatus.String
	if eolDate.Valid {
		t := eolDate.Time
		d.EOLDate = &t
	}
	if securityCount.Valid {
		n := int(securityCount.Int64)
		d.SecurityUpdatesCount = &n
	}
	if proxmoxStorages != "" {
		_ = json.Unmarshal([]byte(proxmoxStorages), &d.ProxmoxStorages)
	}
	if dcRaw != "" {
		d.DomainController = &shared.DCInfo{}
		if json.Unmarshal([]byte(dcRaw), d.DomainController) != nil {
			d.DomainController = nil
		}
	}
	if siteID.Valid {
		v := siteID.String
		d.SiteID = &v
		d.SiteName = siteName.String
		d.ClientID = clientID.String
		d.ClientName = clientName.String
	}
	d.MemoryBytes = uint64(mem)
	if lastSeen.Valid {
		t := lastSeen.Time
		d.LastSeen = &t
	}
	if users != "" {
		d.LoggedInUsers = strings.Split(users, ",")
	}
	if agentDisabled != "" {
		d.AgentDisabled = strings.Split(agentDisabled, ",")
	}
	if updatesCount.Valid {
		n := int(updatesCount.Int64)
		d.UpdatesCount = &n
	}
	if updatesCheckedAt.Valid {
		t := updatesCheckedAt.Time
		d.UpdatesCheckedAt = &t
	}
	return &d, nil
}

// join verbindet IP-Strings kommasepariert (Interfaces werden bei jedem Checkin ersetzt).
func join(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

// dcJSON speichert die DC-Rolle als JSON ("" = kein Domänencontroller).
func dcJSON(dc *shared.DCInfo) string {
	if dc == nil {
		return ""
	}
	b, _ := json.Marshal(dc)
	return string(b)
}

// jsonOrEmpty speichert einen optionalen Wert als JSON, nil als leeren Text.
func jsonOrEmpty[T any](v *T) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}
