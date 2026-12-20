package api

import (
	"net/http"
	"regexp"
	"strings"
)

// Demo-Modus (ROSTER_DEMO=true): öffentliche Instanz mit simulierten Geräten
// (cmd/demo-sim), Zugang für alle Besucher über dasselbe Konto. Gesperrt ist, was
//   - vom Server aus nach außen wirkt (Alarmkanäle/E-Mail/Webhooks, Proxmox-API,
//     LDAP/OIDC, Außen-Scan, Selbstsicherung),
//   - andere Besucher aussperrt (Passwort, 2FA, Benutzer, Rollen, Anmeldeeinstellungen),
//   - echte Geräte in die Demo holt (Enrollment-Tokens) oder
//   - viel Platz kostet bzw. der Simulator nicht kann (Datei-Uploads, Fernsteuerung).
// Alles andere bleibt bedienbar; die Datenbank wird regelmäßig zurückgesetzt.

const demoBlockedMsg = "In der Demo nicht verfügbar"

type demoRule struct {
	method string // "" = jede Methode
	re     *regexp.Regexp
}

func demoPath(method, pattern string) demoRule {
	// {id} u. Ä. → ein Pfadsegment; „*“ am Ende → beliebiger Rest.
	p := regexp.QuoteMeta(pattern)
	p = regexp.MustCompile(`\\\{[^}]+\\\}`).ReplaceAllString(p, `[^/]+`)
	p = strings.ReplaceAll(p, `\*`, `.*`)
	return demoRule{method: method, re: regexp.MustCompile("^/api/v1" + p + "$")}
}

var demoRules = []demoRule{
	// Eigenes Konto: würde alle anderen Besucher aussperren.
	demoPath("POST", "/auth/me/password"),
	demoPath("POST", "/auth/2fa/*"),
	// Benutzer, Rollen, Anmeldung über Verzeichnis/SSO.
	demoPath("", "/users*"),
	demoPath("POST", "/roles*"), demoPath("PUT", "/roles/*"), demoPath("DELETE", "/roles/*"),
	demoPath("PUT", "/settings/auth"), demoPath("POST", "/settings/auth/*"),
	// Enrollment: keine echten Geräte in die öffentliche Demo; das Token des Simulators bleibt geheim.
	demoPath("", "/enrollment-tokens*"),
	// Vom Server nach außen: Alarmkanäle (E-Mail, Pushover, Webhooks …), Alarmeinstellungen,
	// Proxmox-API-Zugänge, Außen-Scan.
	demoPath("POST", "/settings/alert-channels*"), demoPath("PUT", "/settings/alert-channels/*"),
	demoPath("DELETE", "/settings/alert-channels/*"),
	demoPath("PUT", "/settings/alerts"),
	demoPath("POST", "/proxmox/hosts"), demoPath("DELETE", "/proxmox/hosts/{id}"),
	demoPath("POST", "/proxmox/hosts/{id}/reboot"),
	demoPath("POST", "/devices/{id}/external-scan"),
	// Server-Einstellungen und Selbstsicherung.
	demoPath("PUT", "/settings/general"), demoPath("PUT", "/settings/security"),
	demoPath("", "/system/backups*"),
	// Datei-Uploads (Platz) und Fernsteuerung (kann der Simulator nicht).
	demoPath("POST", "/devices/{id}/write-file"), demoPath("POST", "/devices/{id}/fs/upload"),
	demoPath("POST", "/devices/{id}/viewer-files/*"),
	demoPath("POST", "/devices/{id}/remote/start"),
}

// demoGuard lehnt im Demo-Modus die gesperrten Anfragen mit 403 ab.
func (s *Server) demoGuard(next http.Handler) http.Handler {
	if !s.cfg.Demo {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if demoBlocked(r.Method, r.URL.Path) {
			s.writeErr(w, http.StatusForbidden, demoBlockedMsg)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func demoBlocked(method, path string) bool {
	for _, rule := range demoRules {
		if (rule.method == "" || rule.method == method) && rule.re.MatchString(path) {
			return true
		}
	}
	return false
}

// demoInfo ergänzt öffentliche Antworten (Login-Seite, Version) um die Demo-Angaben.
func (s *Server) demoInfo(out map[string]any) {
	if !s.cfg.Demo {
		return
	}
	out["demo"] = true
	if s.cfg.DemoUser != "" {
		out["demo_user"] = s.cfg.DemoUser
		out["demo_password"] = s.cfg.DemoPassword
	}
}
