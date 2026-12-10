package store_test

import (
	"context"
	"testing"

	"github.com/boonkerz/roster/internal/server/auth"
	"github.com/boonkerz/roster/internal/server/model"
	"github.com/boonkerz/roster/internal/server/store"
	"github.com/boonkerz/roster/internal/shared"
)

func TestDockerImageUpdateRoundtrip(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	dev := &model.Device{ID: store.NewID(), Hostname: "docker", OS: "debian"}
	if err := st.CreateDevice(ctx, dev, auth.HashToken("d")); err != nil {
		t.Fatal(err)
	}
	in := []shared.DockerImage{
		{Repository: "nginx", Tag: "latest", ImageID: "abc", Update: "available", UpdateChecked: "2026-12-10T10:00:00Z"},
		{Repository: "local/app", Tag: "dev", ImageID: "def", Update: "unknown", UpdateError: "nicht in der Registry oder privat (docker login)"},
		{Repository: "redis", Tag: "7", ImageID: "ghi"},
	}
	if err := st.ReplaceDockerImages(ctx, dev.ID, in); err != nil {
		t.Fatal(err)
	}
	out, err := st.DockerImagesFor(ctx, dev.ID)
	if err != nil || len(out) != 3 {
		t.Fatalf("%v %+v", err, out)
	}
	by := map[string]model.DockerImage{}
	for _, im := range out {
		by[im.Repository] = im
	}
	if by["nginx"].Update != "available" || by["nginx"].UpdateChecked == "" || by["local/app"].UpdateError == "" || by["redis"].Update != "" {
		t.Fatalf("%+v", by)
	}
}
