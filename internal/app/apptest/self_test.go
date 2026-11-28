package apptest

import (
	"context"
	"testing"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

func TestTheFakesUpdateOfSoft(t *testing.T) {
	ctx := context.Background()
	_, err := NewFake(Programs()).UpdateSoft(ctx, nil)
	errtest.Route(t, err, "Fake.UpdateSoft.FakeSoftNotInstalled")
	f := NewFake(append(Programs(), SoftPrograms()...))
	results, err := f.UpdateSoft(ctx, nil)
	if err != nil || len(results) != 2 || results[0].Name != "gsoft" || !results[0].Updated || results[0].After != "v0.12.1" || results[1].Updated {
		t.Errorf("UpdateSoft() = %+v, %v", results, err)
	}
}
