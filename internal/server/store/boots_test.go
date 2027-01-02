package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/server/store/storetest"
)

func TestRecordBoot(t *testing.T) {
	st, err := store.Open(storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	d := &model.Device{ID: "bootdev", Hostname: "h"}
	if err := st.CreateDevice(ctx, d, "tok"); err != nil {
		t.Fatal(err)
	}
	store.ForgetBoot("bootdev")
	b1 := time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	// Erster Check-in nach der Anmeldung: Start ohne „davor“.
	if err := st.RecordBoot(ctx, "bootdev", b1, nil); err != nil {
		t.Fatal(err)
	}
	// Weitere Check-ins mit leicht schwankender Uptime: kein neuer Start.
	seen := b1.Add(5 * time.Hour)
	for _, j := range []time.Duration{20 * time.Second, -40 * time.Second, time.Minute} {
		if err := st.RecordBoot(ctx, "bootdev", b1.Add(j), &seen); err != nil {
			t.Fatal(err)
		}
	}
	// Neustart: neuer Start, letzte Meldung davor gemerkt.
	b2 := seen.Add(2 * time.Minute)
	if err := st.RecordBoot(ctx, "bootdev", b2, &seen); err != nil {
		t.Fatal(err)
	}
	// Nach Server-Neustart (Cache leer) zählt der gespeicherte Stand.
	store.ForgetBoot("bootdev")
	later := b2.Add(time.Hour)
	if err := st.RecordBoot(ctx, "bootdev", b2.Add(30*time.Second), &later); err != nil {
		t.Fatal(err)
	}
	boots, err := st.DeviceBoots(ctx, "bootdev", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(boots) != 2 || !boots[0].BootAt.Equal(b2) || boots[0].LastSeenBefore == nil || !boots[0].LastSeenBefore.Equal(seen) || boots[1].LastSeenBefore != nil {
		t.Fatalf("%+v", boots)
	}
}
