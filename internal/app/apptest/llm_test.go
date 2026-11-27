package apptest

import (
	"context"
	"testing"

	"github.com/rm4n0s/soft/internal/app"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/store"
)

func TestTheFakesReviewAndAbout(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name string
		ask  func(f *Fake, confirm app.Confirm) (app.Report, error)
		kind string
	}{
		{name: "review", ask: func(f *Fake, c app.Confirm) (app.Report, error) { return f.Review(ctx, "viewer", c, nil) }, kind: store.ReportReview},
		{name: "about", ask: func(f *Fake, c app.Confirm) (app.Report, error) { return f.About(ctx, "viewer", c, nil) }, kind: store.ReportAbout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := NewFake(Programs())
			var asked app.Question
			r, err := tt.ask(f, func(_ context.Context, q app.Question) (bool, error) { asked = q; return true, nil })
			if err != nil || r.Kind != tt.kind || asked.Kind != tt.kind || asked.Program != "viewer" {
				t.Fatalf("report %+v, question %+v, %v", r, asked, err)
			}
			kept, err := f.Reports(ctx, "viewer")
			if err != nil || len(kept) != 1 || kept[0].Kind != tt.kind {
				t.Errorf("kept %+v, %v", kept, err)
			}
			_, err = tt.ask(f, func(context.Context, app.Question) (bool, error) { return false, nil })
			errtest.Route(t, err, "Fake.askModel.FakeDeclined")
		})
	}
}

func TestTheFakesKey(t *testing.T) {
	ctx := context.Background()
	f := NewFake(nil)
	if stored, err := f.KeyStatus(ctx); err != nil || stored {
		t.Fatalf("a new fake has a key: %v, %v", stored, err)
	}
	if err := f.SetKey(ctx, "sk-ant-test"); err != nil || f.Key() != "sk-ant-test" {
		t.Fatalf("SetKey: %v, key %q", err, f.Key())
	}
	for _, c := range f.Calls() {
		if c != "KeyStatus" && c != "SetKey" {
			t.Errorf("call %q", c)
		}
	}
	if removed, err := f.RemoveKey(ctx); err != nil || !removed || f.Key() != "" {
		t.Errorf("RemoveKey: %v, %v, key %q", removed, err, f.Key())
	}
}
