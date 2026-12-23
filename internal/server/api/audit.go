package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// statusRecorder merkt sich den geschriebenen HTTP-Status für das Audit-Log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// auditActions bildet "METHOD Route-Muster" auf lesbare Aktionen ab.
var auditActions = map[string]string{
	"POST /devices/{id}/run":                  "Skript ausgeführt",
	"POST /devices/{id}/checks/{checkID}/run": "Check neu ausgeführt",
	"POST /devices/{id}/tasks/{taskID}/run":   "Task neu gestartet",
	"POST /devices/{id}/external-scan":        "Außen-Erreichbarkeit geprüft",
	"POST /devices/{id}/reboot":               "Gerät neu gestartet",
	"POST /devices/{id}/update-agent":         "Agent-Update angestoßen",
	"POST /devices/{id}/read-file":            "Datei heruntergeladen",
	"POST /devices/{id}/write-file":           "Datei hochgeladen",
	"POST /devices/{id}/bitlocker":            "BitLocker-Status abgefragt",
	"POST /devices/{id}/revoke":               "Agent-Token widerrufen",
	"DELETE /devices/{id}":                    "Gerät gelöscht",
	"POST /devices/{id}/wake":                 "Wake-on-LAN",
	"POST /devices/{id}/service-control":      "Dienst gesteuert",
	"POST /devices/{id}/process-kill":         "Prozess beendet",
	"POST /devices/{id}/scan-updates":         "Update-Scan gestartet",
	"POST /devices/{id}/install-updates":      "Updates installiert",
	"PUT /devices/{id}/patches/approve":       "Patch genehmigt",
	"PUT /patches/approve":                    "Patches genehmigt (Patch-Übersicht)",
	"POST /eol/refresh":                       "Support-Ende neu bewertet",
	"PUT /security/fim/ack":                   "Datei-Änderungen bestätigt",
	"PUT /security/incidents/{id}":            "Sicherheitsvorfall bearbeitet",
	"PUT /settings/security":                  "Sicherheitsüberwachung konfiguriert",
	"POST /devices/{id}/compliance-scan":      "Compliance-Prüfung angestoßen",
	"POST /devices/{id}/block-ip":             "IP gesperrt",
	"POST /devices/{id}/unblock-ip":           "IP-Sperre aufgehoben",
	"POST /devices/{id}/lock-user":            "Konto gesperrt",
	"POST /devices/{id}/unlock-user":          "Konto entsperrt",
	"POST /policies/{id}/responses":           "Active-Response-Regel angelegt",
	"PUT /responses/{id}":                     "Active-Response-Regel geändert",
	"DELETE /responses/{id}":                  "Active-Response-Regel gelöscht",
	"POST /devices/{id}/fim/rescan":           "Datei-Integrität geprüft",
	"POST /devices/{id}/fim/reset":            "Datei-Integrität: Baseline neu gesetzt",
	"PUT /devices/{id}/site":                  "Standort geändert",
	"PUT /devices/{id}/notes":                 "Notizen geändert",
	"PUT /devices/{id}/groups":                "Tags geändert",
	"POST /bulk/run-script":                   "Sammelaktion: Skript",
	"POST /bulk/scan-updates":                 "Sammelaktion: Update-Scan",
	"POST /bulk/install-updates":              "Sammelaktion: Updates installiert",
	"POST /bulk/install-package":              "Sammelaktion: Software installiert",
	"POST /bulk/reboot":                       "Sammelaktion: Neustart",
	"POST /bulk/update-agent":                 "Sammelaktion: Agent aktualisieren",
	"POST /backups/{id}/prune":                "Backups aufgeräumt",
	"POST /policies":                          "Richtlinie angelegt",
	"PUT /policies/{id}":                      "Richtlinie geändert",
	"DELETE /policies/{id}":                   "Richtlinie gelöscht",
	"POST /policies/{id}/checks":              "Check hinzugefügt",
	"DELETE /checks/{id}":                     "Check gelöscht",
	"POST /policies/{id}/tasks":               "Task hinzugefügt",
	"DELETE /tasks/{id}":                      "Task gelöscht",
	"POST /policies/{id}/assignments":         "Zuweisung hinzugefügt",
	"POST /scripts":                           "Skript angelegt",
	"PUT /scripts/{id}":                       "Skript geändert",
	"DELETE /scripts/{id}":                    "Skript gelöscht",
	"POST /maintenance":                       "Wartungsfenster angelegt",
	"DELETE /maintenance/{id}":                "Wartungsfenster gelöscht",
	"POST /report-schedules":                  "Berichtsplan angelegt",
	"DELETE /report-schedules/{id}":           "Berichtsplan gelöscht",
	"POST /settings/alert-channels":           "Alarm-Kanal angelegt",
	"PUT /settings/alert-channels/{id}":       "Alarm-Kanal geändert",
	"DELETE /settings/alert-channels/{id}":    "Alarm-Kanal gelöscht",
	"POST /auth/me/password":                  "Passwort geändert",
	"POST /auth/2fa/enable":                   "2FA aktiviert",
	"POST /auth/2fa/disable":                  "2FA deaktiviert",
	"POST /auth/2fa/recovery":                 "Backup-Codes erneuert",
	"POST /auth/logout":                       "Abgemeldet",
	"POST /enrollment-tokens":                 "Enrollment-Token erstellt",
	"POST /users":                             "Benutzer angelegt",
	"DELETE /users/{id}":                      "Benutzer gelöscht",
	"POST /users/{id}/reset-2fa":              "2FA zurückgesetzt (Admin)",
}

func auditAction(method, pattern string) string {
	if a, ok := auditActions[method+" "+pattern]; ok {
		return a
	}
	return method + " " + pattern
}

// handleListAudit liefert Audit-Einträge, neueste zuerst (Admin). Query:
// limit (≤1000, Standard 300), before (RFC 3339, für die nächste Seite: ts des letzten
// Eintrags), user, device, q (Suche in Aktion/Detail/Pfad/Hostname).
func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.AuditFilter{Username: q.Get("user"), DeviceID: q.Get("device"), Query: q.Get("q")}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil {
		f.Limit = n
	}
	if b := q.Get("before"); b != "" {
		t, err := time.Parse(time.RFC3339Nano, b)
		if err != nil {
			s.writeErr(w, http.StatusBadRequest, "before muss ein RFC-3339-Zeitpunkt sein")
			return
		}
		f.Before = &t
	}
	items, err := s.store.QueryAudit(r.Context(), f)
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.writeJSON(w, http.StatusOK, items)
}

// logAudit schreibt einen expliziten Audit-Eintrag (z.B. Login) außerhalb der Middleware.
func (s *Server) logAudit(r *http.Request, userID, username, action string, status int) {
	s.logAuditDetail(r, userID, username, action, "", status)
}

func (s *Server) logAuditDetail(r *http.Request, userID, username, action, detail string, status int) {
	_ = s.store.InsertAudit(context.WithoutCancel(r.Context()), model.AuditEntry{
		TS: time.Now().UTC(), UserID: userID, Username: username,
		Action: action, Method: r.Method, Path: auditPath(r), Status: status, IP: s.clientIP(r),
		DeviceID: auditDeviceID(r), Detail: detail,
	})
}

// auditDeviceID: Gerät aus /devices/{id}/… (Route-Parameter, sonst Pfad).
func auditDeviceID(r *http.Request) string {
	p := strings.TrimPrefix(r.URL.Path, "/api/v1")
	if !strings.HasPrefix(p, "/devices/") {
		return ""
	}
	if id := chi.URLParam(r, "id"); id != "" {
		return id
	}
	return ""
}

// sensitiveQuery: Query-Parameter, die nie ins Audit-Log dürfen.
var sensitiveQuery = map[string]bool{"token": true, "password": true, "pass": true, "secret": true, "key": true, "pending": true}

// auditPath: Pfad samt Query (z. B. Zielpfad beim Hochladen), ohne geheime Parameter.
func auditPath(r *http.Request) string {
	if r.URL.RawQuery == "" {
		return r.URL.Path
	}
	q := r.URL.Query()
	for k := range q {
		if sensitiveQuery[strings.ToLower(k)] {
			q.Del(k)
		}
	}
	if len(q) == 0 {
		return r.URL.Path
	}
	return r.URL.Path + "?" + q.Encode()
}

// auditBodyKeys: Felder aus JSON-Bodies, die ins Audit-Detail übernommen werden. Bewusst
// eine Positivliste – Passwörter, Tokens, Konfigurationen und Skriptinhalte bleiben draußen.
var auditBodyKeys = []string{
	"script_id", "path", "name", "service", "action", "pid", "package_id", "cidr", "ip",
	"target_type", "target_id", "device_id", "shell", "runas", "monitor", "mode", "username",
	"label", "role", "approved", "security_only", "dry_run",
}

const auditBodyMax = 64 << 10

// captureAuditBody liest einen kleinen JSON-Body vorab (der Handler bekommt ihn
// unverändert) und liefert die Positivlisten-Felder als „key=wert; …“.
func (s *Server) captureAuditBody(r *http.Request) string {
	if r.Body == nil || !strings.Contains(r.Header.Get("Content-Type"), "json") ||
		r.ContentLength > auditBodyMax {
		return ""
	}
	buf, err := io.ReadAll(io.LimitReader(r.Body, auditBodyMax+1))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf), r.Body))
	if err != nil || len(buf) > auditBodyMax {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(buf, &m) != nil {
		return ""
	}
	var parts []string
	for _, k := range auditBodyKeys {
		v, ok := m[k]
		if !ok || v == nil || v == "" {
			continue
		}
		str := fmt.Sprint(v)
		if k == "script_id" {
			if sc, err := s.store.ScriptByID(r.Context(), str); err == nil && sc != nil {
				str = fmt.Sprintf("%s (%s)", sc.Name, str)
			}
		}
		if len(str) > 300 {
			str = str[:300] + "…"
		}
		parts = append(parts, k+"="+str)
	}
	if ids, ok := m["device_ids"].([]any); ok && len(ids) > 0 {
		parts = append(parts, fmt.Sprintf("device_ids=%d Gerät(e)", len(ids)))
	}
	return strings.Join(parts, "; ")
}

// audit protokolliert ändernde Anfragen (POST/PUT/DELETE) angemeldeter Nutzer.
func (s *Server) audit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		detail := s.captureAuditBody(r)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		pattern := ""
		if rc := chi.RouteContext(r.Context()); rc != nil {
			pattern = strings.TrimPrefix(rc.RoutePattern(), "/api/v1")
		}
		if pattern == "/auth/me/theme" || pattern == "/auth/me/prefs/{key}" {
			return // Theme-Wechsel und UI-Einstellungen sind nicht auditrelevant
		}
		if pattern == "/devices/{id}/fs/upload" {
			return // protokolliert der Handler selbst – mit Pfad und Größe
		}
		var uid, uname string
		if u := userFrom(r.Context()); u != nil {
			uid, uname = u.ID, u.Username
		}
		// Eigener Kontext: die Antwort ist schon geschrieben, r.Context() ggf. beendet.
		_ = s.store.InsertAudit(context.Background(), model.AuditEntry{
			TS: time.Now().UTC(), UserID: uid, Username: uname,
			Action: auditAction(r.Method, pattern), Method: r.Method,
			Path: auditPath(r), Status: rec.status, IP: s.clientIP(r),
			DeviceID: auditDeviceID(r), Detail: detail,
		})
	})
}
