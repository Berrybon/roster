package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/shared"
)

// fileCapTTL ist die (gleitende) Lebensdauer einer Datei-Capability des nativen
// Viewers. Bewusst von der VNC-Session entkoppelt (die nach remoteSessionTTL aus
// der Session-Map entfernt wird), damit der Dateimanager auch in langen Sitzungen
// funktioniert. Jede Nutzung verlängert die Frist – aber nie über fileCapMaxAge.
const (
	fileCapTTL    = 30 * time.Minute
	fileCapMaxAge = 12 * time.Hour // feste Obergrenze ab Ausstellung
)

type fileCap struct {
	deviceID string
	user     string // wer die Fernsteuerung gestartet hat (für das Audit-Log)
	userID   string
	// Zugang, mit dem /remote/start aufgerufen wurde (Session-Cookie oder API-Token).
	// Das Datei-Token gilt nur, solange dieser Zugang gilt: Abmelden, Widerruf,
	// Passwortwechsel, Löschen oder Herabstufen des Nutzers beenden es.
	credKind string // "session" | "token" | "" (nur Tests)
	credHash string
	created  time.Time
	expiry   time.Time
}

// fileCapHub bildet ein Viewer-Datei-Token auf ein Gerät ab. Das Token ist eine
// hochentropische 128-bit-Capability (newSessionID), die nur ein Admin via
// /remote/start erhält; viewerFileAuth prüft zusätzlich den ausstellenden Zugang.
type fileCapHub struct {
	mu   sync.Mutex
	caps map[string]fileCap
}

func newFileCapHub() *fileCapHub {
	h := &fileCapHub{caps: map[string]fileCap{}}
	go h.gc()
	return h
}

func (h *fileCapHub) add(token, deviceID string) { h.put(token, fileCap{deviceID: deviceID}) }

func (h *fileCapHub) put(token string, c fileCap) {
	now := time.Now()
	c.created, c.expiry = now, now.Add(fileCapTTL)
	h.mu.Lock()
	h.caps[token] = c
	h.mu.Unlock()
}

// userOf liefert den Nutzer, für den das Token ausgestellt wurde.
func (h *fileCapHub) userOf(token string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.caps[token].user
}

// get liefert die Capability ohne die Frist zu verlängern.
func (h *fileCapHub) get(token string) (fileCap, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.caps[token]
	return c, ok
}

func (h *fileCapHub) revoke(token string) {
	h.mu.Lock()
	delete(h.caps, token)
	h.mu.Unlock()
}

// resolve liefert die Geräte-ID zum Token und verlängert die Frist (sliding TTL,
// gedeckelt durch fileCapMaxAge).
func (h *fileCapHub) resolve(token string) (string, bool) {
	c, ok := h.resolveCap(token)
	return c.deviceID, ok
}

func (h *fileCapHub) resolveCap(token string) (fileCap, bool) {
	if token == "" {
		return fileCap{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.caps[token]
	now := time.Now()
	if !ok || now.After(c.expiry) || (!c.created.IsZero() && now.Sub(c.created) > fileCapMaxAge) {
		delete(h.caps, token)
		return fileCap{}, false
	}
	c.expiry = now.Add(fileCapTTL)
	if !c.created.IsZero() && c.expiry.After(c.created.Add(fileCapMaxAge)) {
		c.expiry = c.created.Add(fileCapMaxAge)
	}
	h.caps[token] = c
	return c, true
}

func (h *fileCapHub) gc() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		h.mu.Lock()
		for tok, c := range h.caps {
			if time.Now().After(c.expiry) {
				delete(h.caps, tok)
			}
		}
		h.mu.Unlock()
	}
}

func viewerToken(r *http.Request) string {
	tok := bearerToken(r)
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	return tok
}

// credentialStillValid: der Zugang, mit dem das Token ausgestellt wurde, ist noch
// gültig und gehört weiterhin einem Admin (dem ursprünglichen Nutzer).
func (s *Server) credentialStillValid(ctx context.Context, c fileCap) bool {
	var (
		u   *model.User
		err error
	)
	switch c.credKind {
	case "session":
		u, err = s.store.UserBySession(ctx, c.credHash)
	case "token":
		u, err = s.store.UserByAPIToken(ctx, c.credHash)
	default:
		return c.userID == "" // nur in Tests ohne Zugang ausgestellt
	}
	return err == nil && u != nil && u.ID == c.userID && u.Role == model.RoleAdmin
}

// auth prüft das Viewer-Token (Bearer-Header oder ?token=), den ausstellenden Zugang
// und dass es zum Gerät der URL passt. Liefert die Geräte-ID oder schreibt 401/403.
func (s *Server) viewerFileAuth(w http.ResponseWriter, r *http.Request) (string, bool) {
	tok := viewerToken(r)
	c, ok := s.fileCaps.resolveCap(tok)
	if ok && !s.credentialStillValid(r.Context(), c) {
		s.fileCaps.revoke(tok)
		ok = false
	}
	if !ok {
		s.writeErr(w, http.StatusUnauthorized, "viewer-token ungültig oder abgelaufen")
		return "", false
	}
	if c.deviceID != chi.URLParam(r, "id") {
		s.writeErr(w, http.StatusForbidden, "token gilt nicht für dieses Gerät")
		return "", false
	}
	return c.deviceID, true
}

// viewerAudit protokolliert eine Dateiaktion des nativen Viewers über HTTP im Namen
// des Nutzers, der die Fernsteuerung gestartet hat.
func (s *Server) viewerAudit(r *http.Request, action string, status int) {
	c, _ := s.fileCaps.get(viewerToken(r))
	s.logAudit(r, c.userID, c.user, action, status)
}

// handleViewerBrowse reiht – wie die Web-UI – eine Verzeichnisauflistung ein.
func (s *Server) handleViewerBrowse(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	id, err := s.queueCommand(r.Context(), devID, "browse_dir", "Dateien auflisten",
		map[string]any{"path": req.Path})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.viewerAudit(r, "Dateien aufgelistet (Viewer): "+req.Path, http.StatusCreated)
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id})
}

// handleViewerReadFile reiht einen Datei-Download ein (Agent lädt die Datei zum Server).
func (s *Server) handleViewerReadFile(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Path == "" {
		s.writeErr(w, http.StatusBadRequest, "pfad fehlt")
		return
	}
	id, err := s.queueCommand(r.Context(), devID, "read_file", "Datei lesen: "+req.Path,
		map[string]any{"path": req.Path})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.viewerAudit(r, "Datei heruntergeladen (Viewer): "+req.Path, http.StatusCreated)
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id})
}

// handleViewerWriteFile nimmt Bytes entgegen und reiht das Schreiben ein (Upload).
func (s *Server) handleViewerWriteFile(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		s.writeErr(w, http.StatusBadRequest, "path fehlt")
		return
	}
	if !s.agentCanReceive(w, r, devID) {
		return
	}
	xfer := newSessionID()
	size, err := s.files.receive(xfer, devID, "", r.Body, r.ContentLength)
	if err != nil {
		s.receiveErr(w, err)
		return
	}
	id, err := s.queueCommand(r.Context(), devID, "write_file", "Datei schreiben: "+path,
		map[string]any{"path": path, "xfer": xfer, "size": size})
	if err != nil {
		s.files.drop(xfer)
		s.mapStoreErr(w, err)
		return
	}
	s.viewerAudit(r, fmt.Sprintf("Datei hochgeladen (Viewer): %s (%s)", path, humanBytes(size)), http.StatusCreated)
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id})
}

// handleViewerMkdir reiht das Anlegen eines Verzeichnisses ein.
func (s *Server) handleViewerMkdir(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Path == "" {
		s.writeErr(w, http.StatusBadRequest, "pfad fehlt")
		return
	}
	id, err := s.queueCommand(r.Context(), devID, "make_dir", "Ordner anlegen: "+req.Path,
		map[string]any{"path": req.Path})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.viewerAudit(r, "Ordner angelegt (Viewer): "+req.Path, http.StatusCreated)
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id})
}

// handleViewerDelete reiht das Löschen einer Datei/eines Verzeichnisses ein.
func (s *Server) handleViewerDelete(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Path == "" {
		s.writeErr(w, http.StatusBadRequest, "pfad fehlt")
		return
	}
	id, err := s.queueCommand(r.Context(), devID, "delete_path", "Löschen: "+req.Path,
		map[string]any{"path": req.Path})
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	s.viewerAudit(r, "Gelöscht (Viewer): "+req.Path, http.StatusCreated)
	s.writeJSON(w, http.StatusCreated, map[string]string{"command_id": id})
}

// handleViewerCommand liefert den Status/Ergebnis eines eingereihten Befehls
// (Polling), auf das Gerät der Capability beschränkt.
func (s *Server) handleViewerCommand(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	cmd, err := s.store.CommandByID(r.Context(), chi.URLParam(r, "cmd"))
	if err != nil {
		s.mapStoreErr(w, err)
		return
	}
	if cmd.DeviceID != devID {
		s.writeErr(w, http.StatusForbidden, "fremdes gerät")
		return
	}
	s.writeJSON(w, http.StatusOK, cmd)
}

// handleViewerFileSession eröffnet eine Datei-Sitzung: der Agent wird geweckt und
// verbindet sich, der Viewer kommt über handleViewerFileWS dazu (Server relayed nur).
func (s *Server) handleViewerFileSession(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	if s.agentLocked(r.Context(), devID, "files") {
		s.writeErr(w, http.StatusForbidden, agentLockedMsg("files"))
		return
	}
	tok := bearerToken(r)
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	sessID := newSessionID()
	sess := &termSession{
		deviceID:  devID,
		agentConn: make(chan *websocket.Conn, 1),
		done:      make(chan struct{}),
		token:     tok,
	}
	s.term.addSession(sessID, sess)
	go func() {
		select {
		case <-sess.done:
		case <-time.After(remoteSessionTTL):
			s.term.takeSession(sessID)
		}
	}()
	s.term.requestWake(devID, shared.WaitResponse{Type: "open_files", Session: sessID})
	s.writeJSON(w, http.StatusCreated, map[string]string{"session": sessID})
}

// handleViewerFileWS nimmt die WS des Viewers an und reicht sie an den Agent durch.
func (s *Server) handleViewerFileWS(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.viewerFileAuth(w, r); !ok {
		return
	}
	sessID := r.URL.Query().Get("session")
	s.term.mu.Lock()
	sess := s.term.session[sessID]
	s.term.mu.Unlock()
	if sess == nil || sess.deviceID != chi.URLParam(r, "id") {
		s.writeErr(w, http.StatusNotFound, "unbekannte session")
		return
	}
	tok := bearerToken(r)
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	user := s.fileCaps.userOf(tok)
	defer s.term.takeSession(sessID)
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: s.wsOriginPatterns(r)})
	if err != nil {
		return
	}
	c.SetReadLimit(8 << 20)
	defer c.CloseNow()
	ctx := r.Context()
	var agent *websocket.Conn
	select {
	case agent = <-sess.agentConn:
	case <-time.After(agentConnectWindow):
		c.Close(websocket.StatusTryAgainLater, "agent nicht erreichbar")
		return
	case <-ctx.Done():
		return
	}
	// Wie relay, aber beide Richtungen werden mitgelesen und Dateiaktionen protokolliert.
	fa := &fileAudit{s: s, r: r, user: user}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer cancel()
		for {
			typ, data, err := agent.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText {
				fa.response(data)
			}
			if err := c.Write(ctx, typ, data); err != nil {
				return
			}
		}
	}()
	func() {
		defer cancel()
		for {
			typ, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageText {
				fa.request(data)
			}
			if err := agent.Write(ctx, typ, data); err != nil {
				return
			}
		}
	}()
	fa.flush() // offene Zusammenfassung (Viewer ohne „end“ beendet)
	close(sess.done)
}

// fileAudit protokolliert die Dateiaktionen einer Viewer-Sitzung. Einzelne Aktionen werden
// einzeln geschrieben; zwischen „begin“ und „end“ (Ordner bzw. mehrere Einträge) entsteht
// stattdessen EIN Eintrag mit Anzahl und Datenmenge – sonst verdrängt ein großer Ordner
// alles andere aus dem Audit-Log.
type fileAudit struct {
	s    *Server
	r    *http.Request
	user string

	mu      sync.Mutex
	lastOp  string
	batch   bool
	label   string
	target  string
	puts    int
	gets    int
	dels    int
	dirs    int
	bytes   int64
	resumed int
}

var fileReqActions = map[string]string{
	"put": "Datei hochgeladen (Viewer)", "get": "Datei heruntergeladen (Viewer)",
	"delete": "Gelöscht (Viewer)", "mkdir": "Ordner angelegt (Viewer)",
}

func (fa *fileAudit) request(data []byte) {
	var req shared.FileReq
	if json.Unmarshal(data, &req) != nil {
		return
	}
	fa.mu.Lock()
	defer fa.mu.Unlock()
	fa.lastOp = req.Op
	switch req.Op {
	case "begin":
		fa.flushLocked()
		fa.batch, fa.label, fa.target = true, req.Label, req.Path
		return
	case "end":
		fa.flushLocked()
		return
	}
	action, ok := fileReqActions[req.Op]
	if !ok {
		return
	}
	if fa.batch {
		switch req.Op {
		case "put":
			fa.puts++
			fa.bytes += req.Size - req.Offset
			if req.Offset > 0 {
				fa.resumed++
			}
		case "get":
			fa.gets++
		case "delete":
			fa.dels++
		case "mkdir":
			fa.dirs++
		}
		return
	}
	text := action + ": " + req.Path
	if req.Op == "put" && req.Size > 0 {
		text += " (" + humanBytes(req.Size) + ")"
		if req.Offset > 0 {
			text += ", fortgesetzt ab " + humanBytes(req.Offset)
		}
	}
	fa.write(text)
}

// response zählt bei Downloads die Größe aus der Antwort des Agents mit.
func (fa *fileAudit) response(data []byte) {
	fa.mu.Lock()
	defer fa.mu.Unlock()
	if !fa.batch || fa.lastOp != "get" {
		return
	}
	var resp shared.FileResp
	if json.Unmarshal(data, &resp) == nil && resp.OK && !resp.EOF {
		fa.bytes += resp.Size
	}
}

func (fa *fileAudit) flush() {
	fa.mu.Lock()
	defer fa.mu.Unlock()
	fa.flushLocked()
}

func (fa *fileAudit) flushLocked() {
	if !fa.batch {
		return
	}
	if text := batchSummary(fa.label, fa.target, fa.puts, fa.gets, fa.dels, fa.dirs, fa.resumed, fa.bytes); text != "" {
		fa.write(text)
	}
	fa.batch, fa.label, fa.target = false, "", ""
	fa.puts, fa.gets, fa.dels, fa.dirs, fa.resumed, fa.bytes = 0, 0, 0, 0, 0, 0
}

// batchSummary formuliert die Zusammenfassung einer Sammelübertragung (rein, getestet).
func batchSummary(label, target string, puts, gets, dels, dirs, resumed int, bytes int64) string {
	var verb string
	var files int
	switch {
	case puts > 0:
		verb, files = "Hochgeladen (Viewer)", puts
	case gets > 0:
		verb, files = "Heruntergeladen (Viewer)", gets
	case dels > 0:
		return fmt.Sprintf("Gelöscht (Viewer): %s – %d Einträge", label, dels)
	case dirs > 0:
		verb = "Ordner angelegt (Viewer)"
	default:
		return "" // nichts übertragen (z. B. alles übersprungen)
	}
	text := verb + ": " + label
	if target != "" {
		if puts > 0 {
			text += " → " + target
		} else {
			text += " → lokal " + target
		}
	}
	text += fmt.Sprintf(" – %d Datei(en), %s", files, humanBytes(bytes))
	if dirs > 0 {
		text += fmt.Sprintf(", %d Ordner", dirs)
	}
	if resumed > 0 {
		text += fmt.Sprintf(", %d fortgesetzt", resumed)
	}
	return text
}

func (fa *fileAudit) write(text string) {
	_ = fa.s.store.InsertAudit(context.WithoutCancel(fa.r.Context()), model.AuditEntry{
		TS: time.Now().UTC(), Username: fa.user, Action: text,
		Method: "FILE", Path: "/devices/" + chi.URLParam(fa.r, "id"), Status: http.StatusOK, IP: fa.s.clientIP(fa.r),
	})
}

// handleViewerBlob streamt die vom Agent hochgeladene Datei an den Viewer.
func (s *Server) handleViewerBlob(w http.ResponseWriter, r *http.Request) {
	devID, ok := s.viewerFileAuth(w, r)
	if !ok {
		return
	}
	b, ok := s.files.take(chi.URLParam(r, "cmd"), devID)
	if !ok {
		s.writeErr(w, http.StatusNotFound, "Datei nicht (mehr) verfügbar")
		return
	}
	defer os.Remove(b.path)
	serveBlob(w, r, b, "")
}
