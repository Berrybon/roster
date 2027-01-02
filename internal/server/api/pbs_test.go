package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/config"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
	"github.com/boonkerz/roster/internal/shared/pbs"
)

func TestPBSPoll(t *testing.T) {
	recent := time.Now().Add(-time.Hour).Unix()
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/api2/json") {
		case "/version":
			fmt.Fprint(w, `{"data":{"version":"4.2","release":"0"}}`)
		case "/status/datastore-usage":
			fmt.Fprint(w, `{"data":[{"store":"main","total":100,"used":95,"avail":5}]}`)
		case "/admin/gc":
			fmt.Fprintf(w, `{"data":[{"store":"main","last-run-state":"OK","last-run-endtime":%d}]}`, recent)
		case "/admin/verify":
			fmt.Fprintf(w, `{"data":[{"id":"v1","store":"main","last-run-state":"OK","last-run-endtime":%d}]}`, recent)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	}))
	defer srv.Close()

	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	p := &model.PBSServer{ID: "p1", Name: "pbs", BaseURL: srv.URL, TokenID: "roster@pbs!mon", TokenSecret: "s", Rules: pbs.DefaultRules()}
	if err := st.CreatePBSServer(ctx, p); err != nil {
		t.Fatal(err)
	}
	s := New(st, config.Config{OfflineAfter: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, "t")

	s.pollPBSServer(ctx, "p1")
	got, err := st.GetPBSServer(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "failing" || !strings.Contains(got.Output, "main: 95 % belegt") || got.Version != "4.2" || got.Data == nil || len(got.Data.Jobs) != 1 || got.TokenSecret != "s" {
		t.Fatalf("Stand: %+v", got)
	}

	// Schwelle hoch: grün.
	r := pbs.DefaultRules()
	r.MaxUsagePct = 98
	if err := st.SetPBSRules(ctx, "p1", r); err != nil {
		t.Fatal(err)
	}
	s.pollPBSServer(ctx, "p1")
	if got, _ = st.GetPBSServer(ctx, "p1"); got.Status != "passing" {
		t.Fatalf("mit 98 %%: %+v", got)
	}

	// Abruf scheitert: Fehler merken, letzter Stand bleibt.
	fail = true
	s.pollPBSServer(ctx, "p1")
	got, _ = st.GetPBSServer(ctx, "p1")
	if got.Status != "unknown" || !strings.Contains(got.Error, "Token ungültig") || got.Data == nil {
		t.Fatalf("nach Fehler: %+v", got)
	}
	list, _ := st.ListPBSServers(ctx)
	if len(list) != 1 || list[0].TokenSecret != "" {
		t.Fatalf("liste: %+v", list)
	}
	if err := st.DeletePBSServer(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
}
