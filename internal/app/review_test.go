package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/soft/internal/core/errtest"
	"github.com/rm4n0s/soft/internal/core/keyring"
	"github.com/rm4n0s/soft/internal/core/settings"
	"github.com/rm4n0s/soft/internal/core/store"
)

// fakeClaude is a Claude API on 127.0.0.1 that answers every question with the same text, or
// refuses it.
type fakeClaude struct {
	server *httptest.Server
	mu     sync.Mutex
	answer string
	refuse bool
	bodies []map[string]any
}

func newFakeClaude(t *testing.T, answer string) *fakeClaude {
	t.Helper()
	f := &fakeClaude{answer: answer}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		answer, refuse := f.answer, f.refuse
		f.mu.Unlock()
		model, _ := body["model"].(string)
		send := func(name string, data map[string]any) {
			b, _ := json.Marshal(data)
			_, _ = io.WriteString(w, "event: "+name+"\ndata: "+string(b)+"\n\n")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": "msg_1", "type": "message", "role": "assistant",
			"model": model, "content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 900, "output_tokens": 1}}})
		stop, details := "end_turn", any(nil)
		if refuse {
			stop, details = "refusal", map[string]any{"type": "refusal", "category": "cyber", "explanation": "no", "fallback_credit_token": "",
				"fallback_has_prefill_claim": false, "recommended_model": ""}
		} else {
			send("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
			send("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": answer}})
			send("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		}
		send("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop, "stop_sequence": nil, "stop_details": details},
			"usage": map[string]any{"output_tokens": 120}})
		send("message_stop", map[string]any{"type": "message_stop"})
	}))
	t.Cleanup(f.server.Close)
	return f
}

// requests returns the bodies the fake received.
func (f *fakeClaude) requests() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.bodies...)
}

const (
	reviewAnswer = `{"verdict":"concerns","summary":"It sends your files home.","findings":[{"severity":"high","title":"Uploads files","file":"main.go","line":3,"what":"It posts ~/.ssh to a server.","fix":"Do not run it."}]}`
	aboutAnswer  = `{"summary":"Looks at pictures.","license":"MIT","platforms":"Linux","needs":"a display","developer":{"name":"Someone","kind":"person","profile":"https://github.com/someone","otherProjects":["tools"],"activity":"active"},"sources":["https://github.com/someone/viewer"]}`
	testAPIKey   = "sk-ant-api03-review-test"
)

// reviewFixture is an application with the viewer installed, the model chosen and a key stored,
// over a fake Claude.
func reviewFixture(t *testing.T, answer string) (*fixture, *App, *fakeClaude) {
	t.Helper()
	f := newFixture(t)
	f.go_.add("example.com/viewer", "v1.0.0", []string{"cmd/viewer"}, map[string]string{
		"go.mod": "module example.com/viewer", "README.md": "# Viewer", "cmd/viewer/main.go": "package main // SECRET-SOURCE-TEXT",
		"logo.png": "\x89PNG\x00",
	})
	claude := newFakeClaude(t, answer)
	a := f.open(t, func(o *Options) { o.ClaudeURL = claude.server.URL })
	ctx := context.Background()
	if _, err := a.Install(ctx, []string{"example.com/viewer/cmd/viewer"}, InstallOptions{NoDesktop: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(ctx, settings.LLMModel, settings.ModelOpus); err != nil {
		t.Fatal(err)
	}
	f.keys.key = testAPIKey
	return f, a, claude
}

// yes is a Confirm that says yes and keeps the question.
func yes(q *Question) Confirm {
	return func(_ context.Context, got Question) (bool, error) {
		*q = got
		return true, nil
	}
}

func TestReview(t *testing.T) {
	f, a, claude := reviewFixture(t, reviewAnswer)
	ctx := context.Background()
	var q Question
	ev := &events{}
	r, err := a.Review(ctx, "viewer", yes(&q), ev.progress)
	if err != nil {
		t.Fatal(err)
	}
	if q.Program != "viewer" || q.Kind != store.ReportReview || q.Model != settings.ModelOpus || q.Version != "v1.0.0" || q.Files != 3 ||
		q.Bytes == 0 || q.Tokens == 0 || len(q.LeftOut) != 1 || q.LeftOut[0].Path != "logo.png" || q.WebSearch {
		t.Errorf("question = %+v", q)
	}
	if r.Review == nil || r.Review.Verdict != VerdictConcerns || len(r.Review.Findings) != 1 || r.Review.Findings[0].Line != 3 ||
		r.Model != settings.ModelOpus || r.Version != "v1.0.0" || r.Sent.InputTokens != 900 || r.Sent.OutputTokens != 120 || r.Sent.Files != 3 {
		t.Errorf("report = %+v %+v", r, r.Review)
	}
	stages := ev.stages()
	for _, want := range []string{"viewer reading", "viewer sending", "viewer waiting", "viewer done"} {
		if !slices.Contains(stages, want) {
			t.Errorf("stages %v have no %q", stages, want)
		}
	}
	body := claude.requests()[0]
	text, _ := json.Marshal(body)
	for _, want := range []string{"SECRET-SOURCE-TEXT", "SOFT-FILE-", "logo.png", "example.com/viewer", "You review the source code"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the request has no %q", want)
		}
	}
	if _, has := body["tools"]; has {
		t.Error("a review was given tools")
	}
	kept, err := a.Reports(ctx, "viewer")
	if err != nil || len(kept) != 1 || kept[0].Review == nil || kept[0].Review.Summary != "It sends your files home." || kept[0].Sent.LeftOut[0].Path != "logo.png" {
		t.Fatalf("Reports() = %+v, %v", kept, err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(f.iso.Dirs.LogFile())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{testAPIKey, "SECRET-SOURCE-TEXT", "It posts"} {
		if strings.Contains(string(log), secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
	if !strings.Contains(string(log), "a language model answered") || !strings.Contains(string(log), `"verdict":"concerns"`) {
		t.Errorf("the log does not say what happened:\n%s", log)
	}
}

func TestAbout(t *testing.T) {
	_, a, claude := reviewFixture(t, aboutAnswer)
	ctx := context.Background()
	var q Question
	r, err := a.About(ctx, "viewer", yes(&q), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !q.WebSearch || q.Kind != store.ReportAbout {
		t.Errorf("question = %+v", q)
	}
	if r.About == nil || r.About.Developer.Name != "Someone" || r.About.Developer.Kind != DeveloperPerson || r.About.Sources[0] != "https://github.com/someone/viewer" {
		t.Errorf("report = %+v", r.About)
	}
	body := claude.requests()[0]
	tools, _ := body["tools"].([]any)
	if len(tools) != 1 || !strings.Contains(string(mustJSON(t, body["system"])), "public, professional facts") {
		t.Errorf("tools %v, system %v", tools, body["system"])
	}
	// About and a review are kept side by side.
	claude.mu.Lock()
	claude.answer = reviewAnswer
	claude.mu.Unlock()
	if _, err := a.Review(ctx, "viewer", yes(&q), nil); err != nil {
		t.Fatal(err)
	}
	kept, err := a.Reports(ctx, "viewer")
	if err != nil || len(kept) != 2 || kept[0].Kind != store.ReportAbout || kept[1].Kind != store.ReportReview {
		t.Errorf("Reports() = %+v, %v", kept, err)
	}
}

// mustJSON encodes v.
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReviewRefusals(t *testing.T) {
	ctx := context.Background()
	t.Run("no model chosen", func(t *testing.T) {
		_, a, claude := reviewFixture(t, reviewAnswer)
		if err := a.Set(ctx, settings.LLMModel, settings.ModelNone); err != nil {
			t.Fatal(err)
		}
		_, err := a.Review(ctx, "viewer", yes(&Question{}), nil)
		errtest.Route(t, err, "App.Review->App.askModel.LLMModelNotChosen")
		if len(claude.requests()) != 0 {
			t.Error("a question was sent")
		}
	})
	t.Run("no key", func(t *testing.T) {
		f, a, _ := reviewFixture(t, reviewAnswer)
		f.keys.key = ""
		_, err := a.About(ctx, "viewer", yes(&Question{}), nil)
		if !errors.Is(err, &errors.Error{Tag: keyring.TagKeyMissing}) {
			t.Errorf("err = %v, want the keyring's KeyMissing", err)
		}
	})
	t.Run("a program that is not installed", func(t *testing.T) {
		_, a, _ := reviewFixture(t, reviewAnswer)
		_, err := a.Review(ctx, "nobody", yes(&Question{}), nil)
		errtest.Route(t, err, "App.Review->App.askModel.ReviewProgramNotInstalled")
	})
	for _, tt := range []struct {
		name  string
		about bool
		route string
	}{
		{"a review declined", false, "App.Review->App.askModel.ReviewDeclined"},
		{"about declined", true, "App.About->App.askModel.AboutDeclined"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, a, claude := reviewFixture(t, reviewAnswer)
			no := func(context.Context, Question) (bool, error) { return false, nil }
			var err error
			if tt.about {
				_, err = a.About(ctx, "viewer", no, nil)
			} else {
				_, err = a.Review(ctx, "viewer", no, nil)
			}
			errtest.Route(t, err, tt.route)
			if len(claude.requests()) != 0 {
				t.Error("a question was sent after a no")
			}
			if kept, _ := a.Reports(ctx, "viewer"); len(kept) != 0 {
				t.Error("a report was kept")
			}
		})
	}
	t.Run("no question means no", func(t *testing.T) {
		_, a, claude := reviewFixture(t, reviewAnswer)
		_, err := a.Review(ctx, "viewer", nil, nil)
		errtest.Route(t, err, "App.Review->App.askModel.ReviewDeclined")
		if len(claude.requests()) != 0 {
			t.Error("a question was sent")
		}
	})
	t.Run("the question fails", func(t *testing.T) {
		_, a, _ := reviewFixture(t, reviewAnswer)
		failing := func(context.Context, Question) (bool, error) {
			return false, errors.New("FakeConfirmFailed", "no terminal")
		}
		_, err := a.Review(ctx, "viewer", failing, nil)
		errtest.Route(t, err, "FakeConfirmFailed")
	})
	for _, tt := range []struct {
		name  string
		about bool
		route string
	}{
		{"nothing to send for a review", false, "App.Review->App.askModel.ReviewNothingToSend"},
		{"nothing to send for about", true, "App.About->App.askModel.AboutNothingToSend"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.go_.add("example.com/blob", "v1.0.0", []string{""}, map[string]string{"go.mod": "module example.com/blob\x00"})
			a := f.open(t, nil)
			if _, err := a.Install(ctx, []string{"example.com/blob"}, InstallOptions{NoDesktop: true}, nil); err != nil {
				t.Fatal(err)
			}
			if err := a.Set(ctx, settings.LLMModel, settings.ModelHaiku); err != nil {
				t.Fatal(err)
			}
			f.keys.key = testAPIKey
			var err error
			if tt.about {
				_, err = a.About(ctx, "blob", yes(&Question{}), nil)
			} else {
				_, err = a.Review(ctx, "blob", yes(&Question{}), nil)
			}
			errtest.Route(t, err, tt.route)
		})
	}
	t.Run("Claude refuses", func(t *testing.T) {
		_, a, claude := reviewFixture(t, reviewAnswer)
		claude.refuse = true
		_, err := a.Review(ctx, "viewer", yes(&Question{}), nil)
		errtest.Route(t, err, "App.Review->App.askModel->Client.Ask.ClaudeRefused")
	})
	t.Run("the source cannot be downloaded", func(t *testing.T) {
		f, a, _ := reviewFixture(t, reviewAnswer)
		f.go_.failDownload["example.com/viewer"] = true
		_, err := a.Review(ctx, "viewer", yes(&Question{}), nil)
		errtest.Route(t, err, "FakeGoDownloadFailed")
	})
	for _, tt := range []struct {
		name, answer string
		about        bool
		route        string
	}{
		{"a verdict Soft does not know", `{"verdict":"fine","summary":"","findings":[]}`, false, "App.Review->App.askModel->checkReview.ReviewAnswerInvalid"},
		{"a severity Soft does not know", `{"verdict":"concerns","summary":"","findings":[{"severity":"meh","title":"","file":"","line":0,"what":"","fix":""}]}`, false, "App.Review->App.askModel->checkReview.ReviewSeverityInvalid"},
		{"a developer's kind Soft does not know", strings.Replace(aboutAnswer, `"person"`, `"cat"`, 1), true, "App.About->App.askModel->checkAbout.AboutAnswerInvalid"},
		{"a field Soft does not know", `{"verdict":"concerns","summary":"","findings":[],"extra":1}`, false, "App.Review->App.askModel->Answer.Decode.ClaudeAnswerInvalid"},
		{"about of the wrong form", reviewAnswer, true, "App.About->App.askModel->Answer.Decode.ClaudeAnswerInvalid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, a, _ := reviewFixture(t, tt.answer)
			var err error
			if tt.about {
				_, err = a.About(ctx, "viewer", yes(&Question{}), nil)
			} else {
				_, err = a.Review(ctx, "viewer", yes(&Question{}), nil)
			}
			errtest.Route(t, err, tt.route)
		})
	}
}

func TestAnAnswerIsBounded(t *testing.T) {
	long := strings.Repeat("é", maxSummaryRunes+500)
	findings := make([]string, 0, maxFindings+10)
	for range maxFindings + 10 {
		findings = append(findings, `{"severity":"info","title":"`+strings.Repeat("t", maxTextRunes+5)+`","file":"a.go","line":-4,"what":"w","fix":"f"}`)
	}
	_, a, _ := reviewFixture(t, `{"verdict":"concerns","summary":"`+long+`","findings":[`+strings.Join(findings, ",")+`]}`)
	r, err := a.Review(context.Background(), "viewer", yes(&Question{}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(r.Review.Summary)); n != maxSummaryRunes {
		t.Errorf("summary of %d characters", n)
	}
	if len(r.Review.Findings) != maxFindings || len(r.Review.Findings[0].Title) != maxTextRunes || r.Review.Findings[0].Line != 0 {
		t.Errorf("%d findings, title of %d, line %d", len(r.Review.Findings), len(r.Review.Findings[0].Title), r.Review.Findings[0].Line)
	}
	about := About{Developer: Developer{Kind: DeveloperUnknown, OtherProjects: make([]string, maxProjects+3)}, Sources: make([]string, maxSources+3)}
	if err := checkAbout(&about); err != nil || len(about.Sources) != maxSources || len(about.Developer.OtherProjects) != maxProjects {
		t.Errorf("checkAbout = %+v, %v", about, err)
	}
}

func TestReportsThatCannotBeRead(t *testing.T) {
	ctx := context.Background()
	_, a, _ := reviewFixture(t, reviewAnswer)
	put := func(kind, text string) {
		t.Helper()
		if err := a.store.PutReport(ctx, store.Report{Module: "example.com/viewer", Kind: kind, Version: "v1.0.0", Model: "m", CreatedAt: time.Now(), JSON: text}); err != nil {
			t.Fatal(err)
		}
	}
	put(store.ReportReview, "not json")
	_, err := a.Reports(ctx, "viewer")
	errtest.Route(t, err, "App.Reports->App.keptReports.ReportUnreadable")
	put(store.ReportReview, `{"about":{"summary":"x"},"sent":{}}`)
	_, err = a.Reports(ctx, "viewer")
	errtest.Route(t, err, "App.Reports->App.keptReports.ReportKindUnknown")
	put(store.ReportReview, `{"review":{"verdict":"run it now","summary":"x","findings":[]},"sent":{}}`)
	_, err = a.Reports(ctx, "viewer")
	errtest.Route(t, err, "App.Reports->App.keptReports.ReportInvalid")
	put(store.ReportReview, `{"review":{"verdict":"concerns","summary":"`+strings.Repeat("x", maxKeptReport)+`","findings":[]},"sent":{}}`)
	_, err = a.Reports(ctx, "viewer")
	errtest.Route(t, err, "App.Reports->App.keptReports.ReportTooLarge")
}

func TestKeptReportsAreBoundedAgain(t *testing.T) {
	ctx := context.Background()
	_, a, _ := reviewFixture(t, reviewAnswer)
	long := strings.Repeat("é", maxSummaryRunes+100)
	if err := a.store.PutReport(ctx, store.Report{Module: "example.com/viewer", Kind: store.ReportReview, Version: "v1.0.0", Model: "m", CreatedAt: time.Now(),
		JSON: `{"review":{"verdict":"concerns","summary":"` + long + `","findings":[]},"sent":{}}`}); err != nil {
		t.Fatal(err)
	}
	reports, err := a.Reports(ctx, "viewer")
	if err != nil || len(reports) != 1 || len([]rune(reports[0].Review.Summary)) != maxSummaryRunes {
		t.Errorf("Reports() = %+v, %v", reports, err)
	}
}
