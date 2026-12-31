package store_test

import (
	"context"
	"testing"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
)

func TestResolveOfflineAlerts(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	cl := &model.Client{ID: store.NewID(), Name: "Acme"}
	st.CreateClient(ctx, cl)
	site := &model.Site{ID: store.NewID(), ClientID: cl.ID, Name: "HQ"}
	st.CreateSite(ctx, site)
	dev := &model.Device{ID: store.NewID(), Hostname: "nb", OS: "windows"}
	st.CreateDevice(ctx, dev, auth.HashToken("t"))
	st.SetDeviceSite(ctx, dev.ID, &site.ID)
	resolve := func() store.OfflineAlertSetting {
		s, err := st.ResolveOfflineAlerts(ctx, dev.ID)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Standard ohne gespeicherte Konfiguration: an.
	if s := resolve(); !s.Enabled || s.Source != "global" {
		t.Fatalf("Standard an erwartet: %+v", s)
	}
	cfg, _ := st.GetAlertConfig(ctx)
	cfg.Enabled, cfg.AlertOffline = true, false
	if err := st.SaveAlertConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if s := resolve(); s.Enabled {
		t.Fatalf("global aus erwartet: %+v", s)
	}
	cfg.AlertOffline = true
	st.SaveAlertConfig(ctx, cfg)

	// Richtlinie am Client schaltet ab, am Standort wieder an (Standort gewinnt).
	mk := func(name, mode, tt, tid string) string {
		p := &model.Policy{ID: store.NewID(), Name: name}
		st.CreatePolicy(ctx, p)
		if err := st.SetPolicyNotifications(ctx, p.ID, model.PolicyNotifications{OfflineAlerts: mode}); err != nil {
			t.Fatal(err)
		}
		a := &model.Assignment{ID: store.NewID(), PolicyID: p.ID, TargetType: tt, TargetID: tid}
		st.AddAssignment(ctx, a)
		return a.ID
	}
	mk("Client aus", "off", "client", cl.ID)
	if s := resolve(); s.Enabled || s.Source != "policy" || s.PolicyName != "Client aus" {
		t.Fatalf("Client-Richtlinie aus erwartet: %+v", s)
	}
	asgS := mk("Standort an", "on", "site", site.ID)
	if s := resolve(); !s.Enabled || s.PolicyName != "Standort an" {
		t.Fatalf("Standort-Richtlinie an erwartet: %+v", s)
	}
	st.DeleteAssignment(ctx, asgS)

	// Geräte-Override gewinnt immer.
	if err := st.SetDeviceOfflineAlerts(ctx, dev.ID, "on"); err != nil {
		t.Fatal(err)
	}
	if s := resolve(); !s.Enabled || s.Source != "device" || s.Inherited {
		t.Fatalf("Geräte-Override an erwartet: %+v", s)
	}
	if m, _ := st.DeviceOfflineAlerts(ctx, dev.ID); m != "on" {
		t.Fatalf("mode %q", m)
	}

	// Kanal-Schalter wird gespeichert und gelesen.
	ch := model.AlertChannel{ID: store.NewID(), Type: "webhook", Name: "W", Enabled: true, Config: map[string]string{}}
	if err := st.SaveAlertChannel(ctx, ch); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.AlertChannel(ctx, ch.ID); got.OfflineAlerts {
		t.Fatal("offline_alerts sollte false sein")
	}
	ch.OfflineAlerts = true
	st.SaveAlertChannel(ctx, ch)
	chs, _ := st.ChannelsForDevice(ctx, dev.ID)
	if len(chs) != 1 || !chs[0].OfflineAlerts {
		t.Fatalf("ChannelsForDevice: %+v", chs)
	}
}
