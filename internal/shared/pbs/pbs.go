// Package pbs fragt einen Proxmox Backup Server über seine API ab (Nur-Lese-Token mit
// den Rollen Audit auf / und DatastoreAudit auf den Datastores) und wertet den Stand
// aus: Datastore-Füllstand, Garbage Collection, Verify-, Sync- und Prune-Jobs sowie
// fehlgeschlagene Verifikationen einzelner Snapshots.
package pbs

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// API beschreibt den Zugang per API-Token.
type API struct {
	BaseURL     string // z. B. https://pbs1:8007
	TokenID     string // USER@REALM!TOKENNAME
	TokenSecret string
	VerifyTLS   bool
}

// Normalize ergänzt Schema und Standard-Port 8007 und entfernt /api2/json.
func Normalize(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	base = strings.TrimSuffix(base, "/api2/json")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "https://" + base
	}
	if u, err := url.Parse(base); err == nil && u.Port() == "" && u.Scheme == "https" {
		u.Host += ":8007"
		base = u.String()
	}
	return base
}

// Getter liest einen API-Pfad (ohne /api2/json) in out (den data-Teil der Antwort).
type Getter func(ctx context.Context, out any, path string) error

// HTTPGetter fragt die API per Token ab.
func HTTPGetter(a API) Getter {
	base := Normalize(a.BaseURL)
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !a.VerifyTLS}, //nolint:gosec // PBS ist meist selbstsigniert; abschaltbar
		},
	}
	auth := "PBSAPIToken=" + strings.TrimSpace(a.TokenID) + ":" + strings.TrimSpace(a.TokenSecret)
	return func(ctx context.Context, out any, path string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api2/json"+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", auth)
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("pbs-api %s: %w", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			msg := strings.TrimSpace(resp.Status)
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				msg += " (Token ungültig?)"
			case http.StatusForbidden:
				msg += " (Berechtigung fehlt – bei PBS braucht sie der Benutzer UND der Token: Audit auf /, DatastoreAudit auf den Datastores)"
			}
			return fmt.Errorf("pbs-api %s: %s", path, msg)
		}
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			return fmt.Errorf("pbs-api %s: %w", path, err)
		}
		return json.Unmarshal(env.Data, out)
	}
}

// Datastore ist der Stand eines Datastores.
type Datastore struct {
	Name         string     `json:"name"`
	Total        uint64     `json:"total"`
	Used         uint64     `json:"used"`
	Avail        uint64     `json:"avail"`
	UsedPct      float64    `json:"used_pct"`
	FullAt       *time.Time `json:"full_at,omitempty"`  // Schätzung des PBS, wann der Datastore voll ist
	GCState      string     `json:"gc_state,omitempty"` // OK oder Fehlertext; leer = nie gelaufen
	GCAt         *time.Time `json:"gc_at,omitempty"`
	GCPending    uint64     `json:"gc_pending,omitempty"` // Bytes, die der nächste GC freigibt
	Groups       int        `json:"groups"`
	Snapshots    int        `json:"snapshots"`
	VerifyFailed int        `json:"verify_failed"`         // Snapshots mit fehlgeschlagener Verifikation
	Unverified   int        `json:"unverified"`            // Snapshots noch ohne Verifikation
	FailedList   []string   `json:"failed_list,omitempty"` // z. B. "ct/100 2027-01-02 11:19"
	LastBackup   *time.Time `json:"last_backup,omitempty"`
	Error        string     `json:"error,omitempty"` // Snapshots nicht lesbar (z. B. Rechte)
}

// Job ist ein Verify-, Sync- oder Prune-Job.
type Job struct {
	Kind     string     `json:"kind"` // verify | sync | prune
	ID       string     `json:"id"`
	Store    string     `json:"store"`
	Remote   string     `json:"remote,omitempty"` // Sync: Quelle "remote:store"
	Schedule string     `json:"schedule,omitempty"`
	State    string     `json:"state,omitempty"` // OK oder Fehlertext; leer = nie gelaufen
	LastAt   *time.Time `json:"last_at,omitempty"`
	NextAt   *time.Time `json:"next_at,omitempty"`
	Disabled bool       `json:"disabled,omitempty"`
}

// Status ist das Ergebnis eines Abrufs.
type Status struct {
	Version    string      `json:"version"`
	Datastores []Datastore `json:"datastores"`
	Jobs       []Job       `json:"jobs"`
}

func unix(v int64) *time.Time {
	if v <= 0 {
		return nil
	}
	t := time.Unix(v, 0).UTC()
	return &t
}

// Collect fragt Version, Datastores, GC, Jobs und Snapshot-Verifikationen ab.
func Collect(ctx context.Context, get Getter) (*Status, error) {
	var ver struct {
		Version string `json:"version"`
		Release string `json:"release"`
	}
	if err := get(ctx, &ver, "/version"); err != nil {
		return nil, err
	}
	st := &Status{Version: ver.Version}
	if ver.Release != "" && ver.Release != "0" {
		st.Version += "." + ver.Release
	}

	var usage []struct {
		Store         string  `json:"store"`
		Total         uint64  `json:"total"`
		Used          uint64  `json:"used"`
		Avail         uint64  `json:"avail"`
		EstimatedFull float64 `json:"estimated-full-date"`
		Error         string  `json:"error"`
	}
	if err := get(ctx, &usage, "/status/datastore-usage"); err != nil {
		return nil, err
	}
	var gcs []struct {
		Store        string `json:"store"`
		State        string `json:"last-run-state"`
		End          int64  `json:"last-run-endtime"`
		PendingBytes uint64 `json:"pending-bytes"`
	}
	_ = get(ctx, &gcs, "/admin/gc") // ältere PBS kennen den Sammelaufruf nicht
	gcBy := map[string]int{}
	for i, g := range gcs {
		gcBy[g.Store] = i
	}
	for _, u := range usage {
		d := Datastore{Name: u.Store, Total: u.Total, Used: u.Used, Avail: u.Avail, Error: u.Error}
		if u.Total > 0 {
			d.UsedPct = float64(int(float64(u.Used)/float64(u.Total)*1000+0.5)) / 10
		}
		if u.EstimatedFull > 0 {
			d.FullAt = unix(int64(u.EstimatedFull))
		}
		if i, ok := gcBy[u.Store]; ok {
			d.GCState, d.GCAt, d.GCPending = gcs[i].State, unix(gcs[i].End), gcs[i].PendingBytes
		}
		snapshots(ctx, get, &d)
		st.Datastores = append(st.Datastores, d)
	}
	sort.Slice(st.Datastores, func(i, j int) bool { return st.Datastores[i].Name < st.Datastores[j].Name })

	type rawJob struct {
		ID          string `json:"id"`
		Store       string `json:"store"`
		Remote      string `json:"remote"`
		RemoteStore string `json:"remote-store"`
		Schedule    string `json:"schedule"`
		State       string `json:"last-run-state"`
		End         int64  `json:"last-run-endtime"`
		Next        int64  `json:"next-run"`
		Disable     bool   `json:"disable"`
	}
	for _, kind := range []string{"verify", "sync", "prune"} {
		var jobs []rawJob
		if err := get(ctx, &jobs, "/admin/"+kind); err != nil {
			continue // z. B. Sync ohne RemoteAudit: übrige Jobs trotzdem werten
		}
		for _, j := range jobs {
			job := Job{Kind: kind, ID: j.ID, Store: j.Store, Schedule: j.Schedule, State: j.State,
				LastAt: unix(j.End), NextAt: unix(j.Next), Disabled: j.Disable}
			if j.Remote != "" {
				job.Remote = j.Remote + ":" + j.RemoteStore
			} else if j.RemoteStore != "" {
				job.Remote = j.RemoteStore
			}
			st.Jobs = append(st.Jobs, job)
		}
	}
	sort.SliceStable(st.Jobs, func(i, j int) bool {
		if st.Jobs[i].Kind != st.Jobs[j].Kind {
			return st.Jobs[i].Kind > st.Jobs[j].Kind // verify, sync, prune
		}
		return st.Jobs[i].ID < st.Jobs[j].ID
	})
	return st, nil
}

// snapshots zählt Gruppen, Snapshots und Verifikationsstände eines Datastores.
func snapshots(ctx context.Context, get Getter, d *Datastore) {
	var snaps []struct {
		Type         string `json:"backup-type"`
		ID           string `json:"backup-id"`
		Time         int64  `json:"backup-time"`
		Verification *struct {
			State string `json:"state"`
		} `json:"verification"`
	}
	if err := get(ctx, &snaps, "/admin/datastore/"+url.PathEscape(d.Name)+"/snapshots"); err != nil {
		d.Error = err.Error()
		return
	}
	groups := map[string]bool{}
	for _, s := range snaps {
		groups[s.Type+"/"+s.ID] = true
		d.Snapshots++
		if t := unix(s.Time); t != nil && (d.LastBackup == nil || t.After(*d.LastBackup)) {
			d.LastBackup = t
		}
		switch {
		case s.Verification == nil:
			d.Unverified++
		case s.Verification.State == "failed":
			d.VerifyFailed++
			if len(d.FailedList) < 10 {
				d.FailedList = append(d.FailedList, s.Type+"/"+s.ID+" "+time.Unix(s.Time, 0).UTC().Format("2006-01-02 15:04"))
			}
		}
	}
	d.Groups = len(groups)
}

// Rules sind die Schwellen der Auswertung.
type Rules struct {
	MaxUsagePct    float64 `json:"max_usage_pct"`              // Datastore voller als das: Fehler (0 = aus)
	MaxJobAgeHours float64 `json:"max_job_age_hours"`          // letzter Lauf eines Jobs älter: Fehler (0 = aus)
	MaxGCAgeDays   float64 `json:"max_gc_age_days"`            // letzte GC älter: Fehler (0 = aus)
	MaxBackupHours float64 `json:"max_backup_hours,omitempty"` // jüngster Snapshot je Datastore älter: Fehler (0 = aus)
	FailUnverified bool    `json:"fail_unverified,omitempty"`  // Snapshots ohne Verifikation als Fehler
	Exclude        string  `json:"exclude,omitempty"`          // Datastores/Jobs (kommagetrennt), die nicht zählen
}

// DefaultRules sind die Vorgaben für einen neuen PBS.
func DefaultRules() Rules {
	return Rules{MaxUsagePct: 85, MaxJobAgeHours: 48, MaxGCAgeDays: 8}
}

func excluded(list, name string) bool {
	for _, p := range strings.Split(list, ",") {
		if p = strings.TrimSpace(p); p != "" && strings.EqualFold(p, name) {
			return true
		}
	}
	return false
}

func hours(d time.Duration) string {
	if d >= 48*time.Hour {
		return fmt.Sprintf("%.0f Tagen", d.Hours()/24)
	}
	return fmt.Sprintf("%.0f h", d.Hours())
}

// Eval wertet den Stand aus: "passing" oder "failing" und eine Zusammenfassung.
func Eval(r Rules, st *Status, now time.Time) (string, string) {
	var probs []string
	for _, d := range st.Datastores {
		if excluded(r.Exclude, d.Name) {
			continue
		}
		p := "Datastore " + d.Name + ": "
		if d.Error != "" {
			probs = append(probs, p+"nicht lesbar ("+d.Error+")")
			continue
		}
		if r.MaxUsagePct > 0 && d.UsedPct >= r.MaxUsagePct {
			probs = append(probs, fmt.Sprintf("%s%.0f %% belegt (Schwelle %.0f %%)", p, d.UsedPct, r.MaxUsagePct))
		}
		if d.GCState != "" && d.GCState != "OK" {
			probs = append(probs, p+"Garbage Collection fehlgeschlagen: "+d.GCState)
		} else if r.MaxGCAgeDays > 0 && d.Snapshots > 0 {
			if d.GCAt == nil {
				probs = append(probs, p+"Garbage Collection lief noch nie")
			} else if age := now.Sub(*d.GCAt); age > time.Duration(r.MaxGCAgeDays*24*float64(time.Hour)) {
				probs = append(probs, p+"letzte Garbage Collection vor "+hours(age))
			}
		}
		if d.VerifyFailed > 0 {
			probs = append(probs, fmt.Sprintf("%s%d Snapshot(s) mit fehlgeschlagener Verifikation (%s)", p, d.VerifyFailed, strings.Join(d.FailedList, ", ")))
		}
		if r.FailUnverified && d.Unverified > 0 {
			probs = append(probs, fmt.Sprintf("%s%d Snapshot(s) noch nicht verifiziert", p, d.Unverified))
		}
		if r.MaxBackupHours > 0 {
			if d.LastBackup == nil {
				probs = append(probs, p+"keine Snapshots")
			} else if age := now.Sub(*d.LastBackup); age > time.Duration(r.MaxBackupHours*float64(time.Hour)) {
				probs = append(probs, p+"jüngster Snapshot vor "+hours(age))
			}
		}
	}
	names := map[string]string{"verify": "Verify-Job", "sync": "Sync-Job", "prune": "Prune-Job"}
	for _, j := range st.Jobs {
		if j.Disabled || excluded(r.Exclude, j.ID) || excluded(r.Exclude, j.Store) {
			continue
		}
		p := names[j.Kind] + " " + j.ID + " (" + j.Store + "): "
		switch {
		case j.State != "" && j.State != "OK":
			probs = append(probs, p+"fehlgeschlagen: "+j.State)
		case r.MaxJobAgeHours > 0 && j.LastAt == nil:
			probs = append(probs, p+"lief noch nie")
		case r.MaxJobAgeHours > 0 && now.Sub(*j.LastAt) > time.Duration(r.MaxJobAgeHours*float64(time.Hour)):
			probs = append(probs, p+"letzter Lauf vor "+hours(now.Sub(*j.LastAt)))
		}
	}
	if len(probs) == 0 {
		return "passing", fmt.Sprintf("PBS %s in Ordnung: %d Datastore(s), %d Job(s)", st.Version, len(st.Datastores), len(st.Jobs))
	}
	return "failing", fmt.Sprintf("%d Problem(e): %s", len(probs), strings.Join(probs, "; "))
}
