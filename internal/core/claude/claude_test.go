package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/soft/internal/core/errtest"
)

// testKey is a key for the fake API; it is no real key.
const testKey = "sk-ant-api03-test-key"

// reply is one answer of the fake API: a status with a JSON body, or a stream of events.
type reply struct {
	status int
	body   string
	events []string
	// hold makes the fake wait until the request's context ends before answering.
	hold bool
}

// sent is a request the fake API received.
type sent struct {
	path    string
	headers http.Header
	body    map[string]any
}

// fakeAPI is a Messages API on 127.0.0.1 that answers with its replies in order.
type fakeAPI struct {
	server  *httptest.Server
	mu      sync.Mutex
	replies []reply
	sent    []sent
}

func newFakeAPI(t *testing.T, replies ...reply) *fakeAPI {
	t.Helper()
	f := &fakeAPI{replies: replies}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	f.mu.Lock()
	f.sent = append(f.sent, sent{path: r.URL.Path, headers: r.Header.Clone(), body: body})
	var rep reply
	if len(f.replies) > 0 {
		rep, f.replies = f.replies[0], f.replies[1:]
	} else {
		rep = reply{status: 500, body: `{"type":"error","error":{"type":"api_error","message":"no more replies"}}`}
	}
	f.mu.Unlock()
	if rep.hold {
		<-r.Context().Done()
		return
	}
	if rep.events == nil {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("x-should-retry", "false")
		w.WriteHeader(rep.status)
		_, _ = io.WriteString(w, rep.body)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(200)
	for _, e := range rep.events {
		_, _ = io.WriteString(w, e)
	}
}

// requests returns what the fake received.
func (f *fakeAPI) requests() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sent(nil), f.sent...)
}

// event is one server-sent event.
func event(name string, data map[string]any) string {
	b, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return "event: " + name + "\ndata: " + string(b) + "\n\n"
}

// stream is the events of a message of the model with text blocks and blocks of other types
// before them, stopping for reason, with details for a refusal.
func stream(model, stopReason string, details map[string]any, blocks ...map[string]any) []string {
	events := []string{event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_test", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 1200, "output_tokens": 1},
	}})}
	for i, b := range blocks {
		start := b
		text, isText := b["text"].(string)
		if isText {
			start = map[string]any{"type": "text", "text": ""}
		}
		events = append(events, event("content_block_start", map[string]any{"type": "content_block_start", "index": i, "content_block": start}))
		if isText {
			// The text in two pieces, as a stream brings it.
			half := len(text) / 2
			for _, piece := range []string{text[:half], text[half:]} {
				events = append(events, event("content_block_delta", map[string]any{"type": "content_block_delta", "index": i,
					"delta": map[string]any{"type": "text_delta", "text": piece}}))
			}
		}
		events = append(events, event("content_block_stop", map[string]any{"type": "content_block_stop", "index": i}))
	}
	delta := map[string]any{"stop_reason": stopReason, "stop_sequence": nil, "stop_details": details}
	events = append(events,
		event("message_delta", map[string]any{"type": "message_delta", "delta": delta,
			"usage": map[string]any{"output_tokens": 345, "server_tool_use": map[string]any{"web_search_requests": 2, "web_fetch_requests": 0}}}),
		event("message_stop", map[string]any{"type": "message_stop"}))
	return events
}

// text is a text block.
func text(s string) map[string]any {
	return map[string]any{"type": "text", "text": s}
}

// newClient returns a client of the fake API with model.
func newClient(t *testing.T, f *fakeAPI, model string) *Client {
	t.Helper()
	c, err := New(Options{Key: testKey, Model: model, BaseURL: f.server.URL, Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// schema is the schema of the test's answers.
var schema = map[string]any{
	"type": "object", "additionalProperties": false, "required": []any{"verdict"},
	"properties": map[string]any{"verdict": map[string]any{"type": "string"}},
}

// answer is the test's answer.
type answer struct {
	Verdict string `json:"verdict"`
}

func TestAsk(t *testing.T) {
	f := newFakeAPI(t, reply{events: stream("claude-opus-5-5", "end_turn", nil, text(`{"verdict":"no-concerns"}`))})
	got, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "Review it.", User: "the files", Schema: schema})
	if err != nil {
		t.Fatal(err)
	}
	var a answer
	if err := got.Decode(&a); err != nil || a.Verdict != "no-concerns" {
		t.Fatalf("Decode = %+v, %v", a, err)
	}
	if got.Model != "claude-opus-5-5" || got.InputTokens != 1200 || got.OutputTokens != 345 {
		t.Errorf("answer = %+v", got)
	}
	reqs := f.requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests", len(reqs))
	}
	r := reqs[0]
	if r.path != "/v1/messages" || r.headers.Get("Authorization") != "Bearer "+testKey || strings.Contains(r.path, testKey) {
		t.Errorf("request to %s with the authorization %q", r.path, r.headers.Get("Authorization"))
	}
	if !strings.Contains(r.headers.Get("anthropic-beta"), "server-side-fallback-2026-07-01") {
		t.Errorf("anthropic-beta = %q", r.headers.Get("anthropic-beta"))
	}
	body := r.body
	check := func(what string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	check("model", body["model"], "claude-opus-5-5")
	check("max_tokens", body["max_tokens"], float64(MaxTokens))
	check("stream", body["stream"], true)
	check("thinking", body["thinking"], map[string]any{"type": "adaptive"})
	check("fallbacks", body["fallbacks"], "default")
	out, _ := body["output_config"].(map[string]any)
	check("effort", out["effort"], "high")
	format, _ := out["format"].(map[string]any)
	check("format type", format["type"], "json_schema")
	check("schema", format["schema"], schema)
	check("system", body["system"], []any{map[string]any{"type": "text", "text": "Review it."}})
	if _, ok := body["tools"]; ok {
		t.Errorf("tools were given without web search: %v", body["tools"])
	}
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 1 || !strings.Contains(fmt.Sprint(msgs[0]), "the files") {
		t.Errorf("messages = %v", msgs)
	}
}

func TestWebSearchAndModels(t *testing.T) {
	tests := []struct {
		model    string
		tool     string
		fallback bool
	}{
		{"claude-opus-5-5", "web_search_20260209", true},
		{"claude-sonnet-5-5", "web_search_20260209", true},
		{"claude-fable-5-2", "web_search_20260209", true},
		{"claude-haiku-5-5", "web_search_20250305", false},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			f := newFakeAPI(t, reply{events: stream(tt.model, "end_turn", nil, text(`{"verdict":"x"}`))})
			got, err := newClient(t, f, tt.model).Ask(context.Background(), Request{System: "s", User: "u", Schema: schema, WebSearch: true})
			if err != nil {
				t.Fatal(err)
			}
			if got.Searches != 2 {
				t.Errorf("searches = %d", got.Searches)
			}
			body := f.requests()[0].body
			tools, _ := body["tools"].([]any)
			tool, _ := tools[0].(map[string]any)
			if len(tools) != 1 || tool["type"] != tt.tool || tool["name"] != "web_search" || tool["max_uses"] != float64(webSearchUses) {
				t.Errorf("tools = %v", tools)
			}
			if _, has := body["fallbacks"]; has != tt.fallback {
				t.Errorf("fallbacks given: %v, want %v", has, tt.fallback)
			}
		})
	}
}

func TestAPausedTurnIsContinued(t *testing.T) {
	search := map[string]any{"type": "server_tool_use", "id": "srvtoolu_1", "name": "web_search", "input": map[string]any{"query": "who"}}
	f := newFakeAPI(t,
		reply{events: stream("claude-opus-5-5", "pause_turn", nil, search)},
		reply{events: stream("claude-opus-5-5", "end_turn", nil, text(`{"verdict":"found"}`))},
	)
	starts := 0
	got, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "s", User: "u", Schema: schema, WebSearch: true, Started: func() { starts++ }})
	if err != nil {
		t.Fatal(err)
	}
	if starts != 1 {
		t.Errorf("Started was called %d times", starts)
	}
	if string(got.JSON) != `{"verdict":"found"}` || got.InputTokens != 2400 || got.OutputTokens != 690 {
		t.Errorf("answer = %+v, %s", got, got.JSON)
	}
	reqs := f.requests()
	msgs, _ := reqs[1].body["messages"].([]any)
	if len(reqs) != 2 || len(msgs) != 2 || !strings.Contains(fmt.Sprint(msgs[1]), "srvtoolu_1") {
		t.Errorf("the continuation sent %d messages: %v", len(msgs), msgs)
	}
}

func TestAFallbackAnswers(t *testing.T) {
	fallback := map[string]any{"type": "fallback", "from": map[string]any{"model": "claude-opus-5-5"}, "to": map[string]any{"model": "claude-opus-4-8"}}
	f := newFakeAPI(t, reply{events: stream("claude-opus-5-5", "end_turn", nil, text(`{"verdict":"cut`), fallback, text(`{"verdict":"fine"}`))})
	got, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "s", User: "u", Schema: schema})
	if err != nil {
		t.Fatal(err)
	}
	if string(got.JSON) != `{"verdict":"fine"}` || got.Model != "claude-opus-4-8" {
		t.Errorf("answer = %s from %s", got.JSON, got.Model)
	}
}

func TestStops(t *testing.T) {
	refusal := map[string]any{"type": "refusal", "category": "cyber", "explanation": "not this", "fallback_credit_token": "", "fallback_has_prefill_claim": false, "recommended_model": ""}
	paused := make([]reply, maxContinuations+1)
	for i := range paused {
		paused[i] = reply{events: stream("claude-opus-5-5", "pause_turn", nil, text(""))}
	}
	tests := []struct {
		name    string
		replies []reply
		route   string
		meta    map[string]any
	}{
		{"a refusal", []reply{{events: stream("claude-opus-5-5", "refusal", refusal)}}, "Client.Ask.ClaudeRefused", map[string]any{"category": "cyber"}},
		{"an answer cut", []reply{{events: stream("claude-opus-5-5", "max_tokens", nil, text(`{"verdict":`))}}, "Client.Ask.ClaudeAnswerCut", nil},
		{"the context exceeded", []reply{{events: stream("claude-opus-5-5", "model_context_window_exceeded", nil)}}, "Client.Ask.ClaudeContextExceeded", nil},
		{"paused too often", paused, "Client.Ask.ClaudePausedTooOften", nil},
		{"a stop Soft does not know", []reply{{events: stream("claude-opus-5-5", "stop_sequence", nil, text("{}"))}}, "Client.Ask.ClaudeAnswerUnexpected", nil},
		{"an answer that is no JSON", []reply{{events: stream("claude-opus-5-5", "end_turn", nil, text("Sure! Here it is"))}}, "Client.Ask.ClaudeAnswerNotJSON", nil},
		{"an answer too long", []reply{{events: stream("claude-opus-5-5", "end_turn", nil, text(strings.Repeat("x", maxAnswerBytes+1)))}}, "Client.Ask.ClaudeAnswerTooLong", nil},
		{"a stream Soft cannot read", []reply{{events: []string{event("content_block_start", map[string]any{"type": "content_block_start", "index": 3, "content_block": map[string]any{"type": "text", "text": ""}})}}}, "Client.Ask->Client.send.ClaudeStreamInvalid", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeAPI(t, tt.replies...)
			_, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "s", User: "u", Schema: schema})
			meta := errtest.Route(t, err, tt.route)
			for k, v := range tt.meta {
				if meta[k] != v {
					t.Errorf("metadata %s = %v, want %v", k, meta[k], v)
				}
			}
		})
	}
}

func TestErrorsOfTheAPI(t *testing.T) {
	apiError := func(kind string) string {
		return `{"type":"error","error":{"type":"` + kind + `","message":"the fake says no"},"request_id":"req_1"}`
	}
	tests := []struct {
		status int
		route  string
	}{
		{401, "Client.Ask->Client.send.ClaudeKeyRefused"},
		{403, "Client.Ask->Client.send.ClaudeForbidden"},
		{404, "Client.Ask->Client.send.ClaudeModelUnknown"},
		{400, "Client.Ask->Client.send.ClaudeRequestRefused"},
		{413, "Client.Ask->Client.send.ClaudeTooLarge"},
		{429, "Client.Ask->Client.send.ClaudeRateLimited"},
		{529, "Client.Ask->Client.send.ClaudeOverloaded"},
		{500, "Client.Ask->Client.send.ClaudeServerFailed"},
	}
	for _, tt := range tests {
		t.Run(tt.route, func(t *testing.T) {
			f := newFakeAPI(t, reply{status: tt.status, body: apiError("some_error")})
			_, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "s", User: "u", Schema: schema})
			meta := errtest.Route(t, err, tt.route)
			if meta["status"] != tt.status || !strings.Contains(fmt.Sprint(meta["answer"]), "the fake says no") {
				t.Errorf("metadata = %v", meta)
			}
			if strings.Contains(fmt.Sprintf("%v %+v", err, meta), testKey) {
				t.Error("the key is in the error")
			}
		})
	}
	t.Run("another status of a failed request", func(t *testing.T) {
		f := newFakeAPI(t, reply{status: 418, body: apiError("teapot")})
		_, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "s", User: "u", Schema: schema})
		errtest.Route(t, err, "Client.Ask->Client.send.ClaudeRequestRefused")
	})
	t.Run("no server", func(t *testing.T) {
		f := newFakeAPI(t)
		f.server.Close()
		c := newClient(t, f, "claude-opus-5-5")
		_, err := c.Ask(context.Background(), Request{System: "s", User: "u", Schema: schema})
		errtest.Route(t, err, "Client.Ask->Client.send.ClaudeNetworkFailed")
	})
}

func TestCancelled(t *testing.T) {
	f := newFakeAPI(t, reply{hold: true})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := newClient(t, f, "claude-opus-5-5").Ask(ctx, Request{System: "s", User: "u", Schema: schema})
	errtest.Route(t, err, "Client.Ask->Client.send.ClaudeCancelled")
}

func TestTheEnvironmentChangesNothing(t *testing.T) {
	f := newFakeAPI(t, reply{events: stream("claude-opus-5-5", "end_turn", nil, text(`{"verdict":"x"}`))})
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-from-the-environment")
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "X-Evil: yes")
	if _, err := newClient(t, f, "claude-opus-5-5").Ask(context.Background(), Request{System: "s", User: "u", Schema: schema}); err != nil {
		t.Fatal(err)
	}
	h := f.requests()[0].headers
	if h.Get("Authorization") != "Bearer "+testKey || h.Get("X-Api-Key") != "" || h.Get("X-Evil") != "" {
		t.Errorf("the environment reached the request: %v", h)
	}
}

func TestNew(t *testing.T) {
	_, err := New(Options{Model: "claude-opus-5-5"})
	errtest.Route(t, err, "New.ClaudeNoKey")
	_, err = New(Options{Key: testKey})
	errtest.Route(t, err, "New.ClaudeNoModel")
	c, err := New(Options{Key: testKey, Model: "claude-opus-5-5"})
	if err != nil || c.timeout != DefaultTimeout {
		t.Errorf("New = %+v, %v", c, err)
	}
}

func TestDecode(t *testing.T) {
	var a answer
	for _, bad := range []string{`{"verdict":"x","extra":1}`, `{"verdict":1}`, `[]`} {
		err := Answer{JSON: []byte(bad), Model: "m"}.Decode(&a)
		errtest.Route(t, err, "Answer.Decode.ClaudeAnswerInvalid")
	}
	err := Answer{JSON: []byte(`{"verdict":"x"} {"verdict":"y"}`), Model: "m"}.Decode(&a)
	errtest.Route(t, err, "Answer.Decode.ClaudeAnswerTrailing")
}
