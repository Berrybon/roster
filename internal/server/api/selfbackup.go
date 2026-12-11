package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// Sicherung von Roster selbst (Datenbank als datenbankneutrale Sicherung, siehe
// store.Backup): täglich automatisch in backup_dir mit Aufbewahrung, auf Knopfdruck, und
// als direkter Download. Wiederhergestellt wird per „roster-server restore“.

const (
	settingSelfBackup     = "self_backup"      // JSON selfBackupSettings
	settingSelfBackupLast = "self_backup_last" // JSON selfBackupResult
	selfBackupMinFree     = 1 << 30            // mindestens 1 GiB frei lassen
)

var selfBackupName = regexp.MustCompile(`^roster-\d{8}-\d{6}\.roster\.gz$`)

type selfBackupSettings struct {
	Enabled bool   `json:"enabled"`
	Time    string `json:"time"` // HH:MM in der eingestellten Zeitzone
	Keep    int    `json:"keep"`
}

type selfBackupResult struct {
	At       time.Time `json:"at"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	File     string    `json:"file,omitempty"`
	Size     int64     `json:"size,omitempty"`
	Rows     int64     `json:"rows,omitempty"`
	Duration float64   `json:"duration_s,omitempty"`
}

type selfBackupFile struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

// selfBackupDir liefert den Ablageordner ("" = keiner, z. B. PostgreSQL ohne backup_dir).
func (s *Server) selfBackupDir() string {
	if s.cfg.BackupDir != "" {
		return s.cfg.BackupDir
	}
	if p, ok := strings.CutPrefix(s.cfg.DatabaseURL, "sqlite://"); ok && p != "" && p != ":memory:" {
		if i := strings.IndexByte(p, '?'); i >= 0 {
			p = p[:i]
		}
		return filepath.Join(filepath.Dir(p), "backups")
	}
	return ""
}

func (s *Server) selfBackupSettings(ctx context.Context) selfBackupSettings {
	c := selfBackupSettings{Time: "03:15", Keep: 7}
	if raw, _ := s.store.GetSetting(ctx, settingSelfBackup); raw != "" {
		_ = json.Unmarshal([]byte(raw), &c)
	}
	if c.Keep < 1 {
		c.Keep = 1
	}
	return c
}

func (s *Server) listSelfBackups() ([]selfBackupFile, error) {
	dir := s.selfBackupDir()
	if dir == "" {
		return nil, nil
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []selfBackupFile
	for _, e := range ents {
		if !selfBackupName.MatchString(e.Name()) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, selfBackupFile{Name: e.Name(), Size: fi.Size(), Created: fi.ModTime().UTC()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name }) // neueste zuerst
	return out, nil
}

// runSelfBackup schreibt eine Sicherung in den Ablageordner und räumt alte ab. Es läuft
// höchstens eine gleichzeitig.
func (s *Server) runSelfBackup(ctx context.Context) (res selfBackupResult) {
	start := time.Now()
	res.At = start.UTC()
	defer func() {
		res.Duration = time.Since(start).Seconds()
		b, _ := json.Marshal(res)
		_ = s.store.SetSetting(context.WithoutCancel(ctx), settingSelfBackupLast, string(b))
		if res.OK {
			s.log.Info("sicherung von roster geschrieben", "datei", res.File, "groesse", res.Size, "zeilen", res.Rows)
		} else {
			s.log.Error("sicherung von roster fehlgeschlagen", "err", res.Error)
		}
	}()
	if !s.selfBackupMu.TryLock() {
		res.Error = "es läuft bereits eine Sicherung"
		return res
	}
	defer s.selfBackupMu.Unlock()

	dir := s.selfBackupDir()
	if dir == "" {
		res.Error = "kein Ablageordner – backup_dir in der Konfiguration setzen"
		return res
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		res.Error = err.Error()
		return res
	}
	// Platz: mindestens 1 GiB und die Größe der letzten Sicherung frei lassen.
	need := uint64(selfBackupMinFree)
	if files, _ := s.listSelfBackups(); len(files) > 0 {
		need += uint64(files[0].Size)
	}
	if free, ok := diskFreeFn(dir); ok && free < need {
		res.Error = fmt.Sprintf("zu wenig freier Speicher im Ablageordner (%d MiB frei, %d MiB nötig)", free>>20, need>>20)
		return res
	}

	name := "roster-" + time.Now().UTC().Format("20060102-150405") + ".roster.gz"
	f, err := os.CreateTemp(dir, ".roster-backup-*")
	if err != nil {
		res.Error = err.Error()
		return res
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	info, err := s.store.Backup(ctx, f, s.version)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(dir, name))
	}
	if err != nil {
		res.Error = err.Error()
		return res
	}
	fi, _ := os.Stat(filepath.Join(dir, name))
	if fi != nil {
		res.Size = fi.Size()
	}
	res.OK, res.File, res.Rows = true, name, info.Rows

	// Aufbewahrung: nur die neuesten keep behalten.
	keep := s.selfBackupSettings(ctx).Keep
	if files, err := s.listSelfBackups(); err == nil {
		for i, f := range files {
			if i >= keep {
				_ = os.Remove(filepath.Join(dir, f.Name))
			}
		}
	}
	return res
}

// RunSelfBackupLoop sichert einmal täglich zur eingestellten Uhrzeit.
func (s *Server) RunSelfBackupLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	lastDay := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := time.Now().In(s.location(ctx))
			c := s.selfBackupSettings(ctx)
			day := now.Format("2006-01-02")
			if !c.Enabled || day == lastDay || now.Format("15:04") < c.Time {
				continue
			}
			// Heute schon gesichert (z. B. vor einem Neustart)? Dann nicht noch einmal.
			var last selfBackupResult
			if raw, _ := s.store.GetSetting(ctx, settingSelfBackupLast); raw != "" {
				_ = json.Unmarshal([]byte(raw), &last)
			}
			lastDay = day
			if last.OK && last.At.In(now.Location()).Format("2006-01-02") == day {
				continue
			}
			s.runSelfBackup(ctx)
		}
	}
}

// --- API (Admin) ---

func (s *Server) handleGetSelfBackups(w http.ResponseWriter, r *http.Request) {
	files, err := s.listSelfBackups()
	if err != nil {
		s.writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var last *selfBackupResult
	if raw, _ := s.store.GetSetting(r.Context(), settingSelfBackupLast); raw != "" {
		last = &selfBackupResult{}
		_ = json.Unmarshal([]byte(raw), last)
	}
	running := !s.selfBackupMu.TryLock()
	if !running {
		s.selfBackupMu.Unlock()
	}
	if files == nil {
		files = []selfBackupFile{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"dir": s.selfBackupDir(), "settings": s.selfBackupSettings(r.Context()),
		"files": files, "last": last, "running": running,
	})
}

func (s *Server) handleSetSelfBackupSettings(w http.ResponseWriter, r *http.Request) {
	var c selfBackupSettings
	if !s.decodeJSON(w, r, &c) {
		return
	}
	if _, err := time.Parse("15:04", c.Time); err != nil {
		s.writeErr(w, http.StatusBadRequest, "Uhrzeit im Format HH:MM angeben")
		return
	}
	if c.Keep < 1 || c.Keep > 365 {
		s.writeErr(w, http.StatusBadRequest, "Aufbewahrung: 1 bis 365 Sicherungen")
		return
	}
	if c.Enabled && s.selfBackupDir() == "" {
		s.writeErr(w, http.StatusBadRequest, "kein Ablageordner – backup_dir in der Konfiguration setzen")
		return
	}
	b, _ := json.Marshal(c)
	if err := s.store.SetSetting(r.Context(), settingSelfBackup, string(b)); err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, c)
}

// handleRunSelfBackup startet eine Sicherung im Hintergrund (kann bei großen
// Datenbanken Minuten dauern).
func (s *Server) handleRunSelfBackup(w http.ResponseWriter, r *http.Request) {
	if s.selfBackupDir() == "" {
		s.writeErr(w, http.StatusBadRequest, "kein Ablageordner – backup_dir in der Konfiguration setzen oder die Sicherung herunterladen")
		return
	}
	if !s.selfBackupMu.TryLock() {
		s.writeErr(w, http.StatusConflict, "es läuft bereits eine Sicherung")
		return
	}
	s.selfBackupMu.Unlock()
	go s.runSelfBackup(context.Background())
	s.writeJSON(w, http.StatusAccepted, map[string]string{"status": "gestartet"})
}

func (s *Server) handleDownloadSelfBackup(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	dir := s.selfBackupDir()
	if dir == "" || !selfBackupName.MatchString(name) {
		s.writeErr(w, http.StatusNotFound, "sicherung nicht gefunden")
		return
	}
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		s.writeErr(w, http.StatusNotFound, "sicherung nicht gefunden")
		return
	}
	defer f.Close()
	fi, _ := f.Stat()
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, fi.ModTime(), f)
}

func (s *Server) handleDeleteSelfBackup(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	dir := s.selfBackupDir()
	if dir == "" || !selfBackupName.MatchString(name) {
		s.writeErr(w, http.StatusNotFound, "sicherung nicht gefunden")
		return
	}
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		s.writeErr(w, http.StatusNotFound, "sicherung nicht gefunden")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleStreamSelfBackup erzeugt eine Sicherung direkt als Download (ohne Ablage).
func (s *Server) handleStreamSelfBackup(w http.ResponseWriter, r *http.Request) {
	name := "roster-" + time.Now().UTC().Format("20060102-150405") + ".roster.gz"
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	if _, err := s.store.Backup(r.Context(), w, s.version); err != nil {
		// Kopfzeilen sind schon raus – der Abbruch macht die Datei unbrauchbar (gzip
		// ohne Abschluss), das merkt jede Wiederherstellung.
		s.log.Error("sicherung (download)", "err", err)
		panic(http.ErrAbortHandler)
	}
}
