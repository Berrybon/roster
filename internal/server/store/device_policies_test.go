package store_test

import (
	"context"
	"testing"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

// TestDevicePolicies: Gerät zeigt direkte, Standort- und Kunden-Richtlinien je einmal.
func TestDevicePolicies(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cl := &model.Client{ID: store.NewID(), Name: "Kunde"}
	must(st.CreateClient(ctx, cl))
	site := &model.Site{ID: store.NewID(), ClientID: cl.ID, Name: "Büro"}
	must(st.CreateSite(ctx, site))
	dev := &model.Device{ID: store.NewID(), Hostname: "srv", OS: "debian"}
	other := &model.Device{ID: store.NewID(), Hostname: "pc", OS: "windows"}
	must(st.CreateDevice(ctx, dev, auth.HashToken("a")))
	must(st.CreateDevice(ctx, other, auth.HashToken("b")))
	must(st.SetDeviceSite(ctx, dev.ID, &site.ID))

	pol := map[string]*model.Policy{}
	for _, n := range []string{"Server", "Basis", "Standort"} {
		pol[n] = &model.Policy{ID: store.NewID(), Name: n}
		must(st.CreatePolicy(ctx, pol[n]))
	}
	assign := func(p, typ, id string) {
		must(st.AddAssignment(ctx, &model.Assignment{ID: store.NewID(), PolicyID: pol[p].ID, TargetType: typ, TargetID: id}))
	}
	assign("Server", "device", dev.ID)
	assign("Basis", "client", cl.ID)
	assign("Basis", "site", site.ID) // doppelt: Standort gewinnt vor Kunde
	assign("Standort", "site", site.ID)

	d, err := st.GetDevice(ctx, dev.ID)
	must(err)
	got := map[string]string{}
	for _, p := range d.Policies {
		got[p.Name] = p.Via
	}
	want := map[string]string{"Server": "device", "Basis": "site", "Standort": "site"}
	if len(d.Policies) != 3 || got["Server"] != want["Server"] || got["Basis"] != want["Basis"] || got["Standort"] != want["Standort"] {
		t.Fatalf("Richtlinien: %+v", d.Policies)
	}
	list, err := st.ListDevices(ctx, nil)
	must(err)
	for _, x := range list {
		if x.ID == other.ID && len(x.Policies) != 0 {
			t.Fatalf("fremdes Gerät hat Richtlinien: %+v", x.Policies)
		}
		if x.ID == dev.ID && len(x.Policies) != 3 {
			t.Fatalf("Liste: %+v", x.Policies)
		}
	}
}
