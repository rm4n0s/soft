// Package claude asks Claude one question through the Claude API and its official Go SDK
// (docs/SPEC.md §7.5, D20): the source of an application and what to do with it go in, and an
// answer in JSON of a fixed schema comes back. It is the only package that imports the SDK
// (§4.2 rule 11). The answer is text that a model wrote after reading code of a stranger: the
// caller checks it and makes it safe before anything shows it.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/rm4n0s/errors"
)

// The Tags of this package's errors.
const (
	TagNoKey            = "ClaudeNoKey"
	TagNoModel          = "ClaudeNoModel"
	TagCancelled        = "ClaudeCancelled"
	TagKeyRefused       = "ClaudeKeyRefused"
	TagForbidden        = "ClaudeForbidden"
	TagModelUnknown     = "ClaudeModelUnknown"
	TagRequestRefused   = "ClaudeRequestRefused"
	TagTooLarge         = "ClaudeTooLarge"
	TagRateLimited      = "ClaudeRateLimited"
	TagOverloaded       = "ClaudeOverloaded"
	TagServerFailed     = "ClaudeServerFailed"
	TagNetworkFailed    = "ClaudeNetworkFailed"
	TagRefused          = "ClaudeRefused"
	TagAnswerCut        = "ClaudeAnswerCut"
	TagContextExceeded  = "ClaudeContextExceeded"
	TagPausedTooOften   = "ClaudePausedTooOften"
	TagAnswerInvalid    = "ClaudeAnswerInvalid"
	TagAnswerTrailing   = "ClaudeAnswerTrailing"
	TagAnswerTooLong    = "ClaudeAnswerTooLong"
	TagAnswerNotJSON    = "ClaudeAnswerNotJSON"
	TagStreamInvalid    = "ClaudeStreamInvalid"
	TagAnswerUnexpected = "ClaudeAnswerUnexpected"
)

// DefaultBaseURL is where the Claude API is.
const DefaultBaseURL = "https://api.anthropic.com"

// The bounds of a request.
const (
	// MaxTokens bounds the answer, thinking included.
	MaxTokens = 64000
	// DefaultTimeout bounds a whole question, its continuations included.
	DefaultTimeout = 15 * time.Minute
	// maxContinuations is how often a paused turn is continued.
	maxContinuations = 5
	// webSearchUses is how many searches about may make.
	webSearchUses = 5
	// maxAnswerBytes bounds the text of an answer.
	maxAnswerBytes = 1 << 20
	// maxErrorBody is how much of the API's answer to a failed request an error keeps.
	maxErrorBody = 2000
)

// fallbackModels are the models that have the server-side fallback for refusals.
var fallbackModels = []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-fable-5-2"}

// basicSearchModels are the models that take the basic web search tool, not the one with dynamic
// filtering.
var basicSearchModels = []string{"claude-haiku-5-5"}

// Options are what a Client needs.
type Options struct {
	// Key is the API key, from the keyring.
	Key string
	// Model is the model of the setting llm.model.
	Model string
	// BaseURL is the API's address; DefaultBaseURL when empty. Tests give a server of their own.
	BaseURL string
	// Timeout bounds a whole question; DefaultTimeout when zero.
	Timeout time.Duration
}

// Client asks Claude. It reads no variable of the environment: the key, the model and the address
// are the ones given.
type Client struct {
	model   string
	timeout time.Duration
	api     anthropic.Client
}

// New returns a client.
func New(opts Options) (*Client, error) {
	if opts.Key == "" {
		return nil, errors.New(TagNoKey, "the client has no API key")
	}
	if opts.Model == "" {
		return nil, errors.New(TagNoModel, "the client has no model")
	}
	base := opts.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	api := anthropic.NewClient(
		option.WithoutEnvironmentDefaults(), // no ANTHROPIC_* variable reaches the SDK
		option.WithAPIKey(opts.Key),
		option.WithBaseURL(base),
		option.WithMaxRetries(2),
		option.WithoutOpenTelemetry(),
	)
	return &Client{model: opts.Model, timeout: timeout, api: api}, nil
}

// Request is one question.
type Request struct {
	// System is the system prompt: what the model is asked to do and how.
	System string
	// User is the user's turn: the files, marked as data, and the question.
	User string
	// Schema is the JSON schema of the answer.
	Schema map[string]any
	// WebSearch gives the model the web search tool.
	WebSearch bool
	// Started, when not nil, is called once, when the answer starts to arrive: the question has
	// been sent and the model works on it.
	Started func()
}

// Answer is what came back.
type Answer struct {
	// JSON is the answer, a JSON object of the request's schema as the API constrained it; Decode
	// checks it.
	JSON []byte
	// Model is the model that answered: the one asked for, or the fallback after a refusal.
	Model string
	// InputTokens and OutputTokens are what the API counted, over every continuation.
	InputTokens, OutputTokens int64
	// Searches is how many web searches the model made.
	Searches int64
}

// Decode reads the answer into v, refusing a field that v does not have, and JSON that is not
// one value.
func (a Answer) Decode(v any) error {
	dec := json.NewDecoder(bytes.NewReader(a.JSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.NewErr(TagAnswerInvalid, err).SetMetadata("model", a.Model)
	}
	if dec.More() {
		return errors.New(TagAnswerTrailing, "the answer holds more than one JSON value", "model", a.Model)
	}
	return nil
}

// params is the request as the API takes it.
func (c *Client) params(req Request) anthropic.BetaMessageNewParams {
	p := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: MaxTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: req.System}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(req.User))},
		Thinking:  anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortHigh,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: req.Schema},
		},
	}
	for _, m := range fallbackModels {
		if m == c.model {
			p.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
			p.Betas = append(p.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
		}
	}
	if req.WebSearch {
		basic := false
		for _, m := range basicSearchModels {
			basic = basic || m == c.model
		}
		if basic {
			p.Tools = []anthropic.BetaToolUnionParam{{OfWebSearchTool20250305: &anthropic.BetaWebSearchTool20250305Param{MaxUses: anthropic.Int(webSearchUses)}}}
		} else {
			p.Tools = []anthropic.BetaToolUnionParam{{OfWebSearchTool20260209: &anthropic.BetaWebSearchTool20260209Param{MaxUses: anthropic.Int(webSearchUses)}}}
		}
	}
	return p
}

// Ask asks the question, streaming the answer, and continues a paused turn (a server tool that
// ran long) up to five times.
func (c *Client) Ask(ctx context.Context, req Request) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	p := c.params(req)
	started := req.Started
	var answer Answer
	var text strings.Builder
	for turn := 0; ; turn++ {
		msg, err := c.send(ctx, p, &started)
		if err != nil {
			return Answer{}, err
		}
		answer.Model = string(msg.Model)
		answer.InputTokens += msg.Usage.InputTokens
		answer.OutputTokens += msg.Usage.OutputTokens
		answer.Searches += msg.Usage.ServerToolUse.WebSearchRequests
		for _, block := range msg.Content {
			switch block.Type {
			case "fallback":
				// Another model took over after a refusal: the answer is what it wrote.
				text.Reset()
			case "text":
				text.WriteString(block.Text)
			}
		}
		if text.Len() > maxAnswerBytes {
			return Answer{}, errors.New(TagAnswerTooLong, "the answer is longer than any answer Soft reads", "model", answer.Model)
		}
		switch msg.StopReason {
		case anthropic.BetaStopReasonEndTurn:
			answer.JSON = []byte(text.String())
			if !json.Valid(answer.JSON) {
				return Answer{}, errors.New(TagAnswerNotJSON, "the answer is not JSON", "model", answer.Model)
			}
			return answer, nil
		case anthropic.BetaStopReasonPauseTurn:
			if turn >= maxContinuations {
				return Answer{}, errors.New(TagPausedTooOften, "the answer paused more often than Soft continues it", "model", answer.Model)
			}
			p.Messages = append(p.Messages, msg.ToParam())
		case anthropic.BetaStopReasonRefusal:
			return Answer{}, errors.New(TagRefused, "Claude declined to answer",
				"model", answer.Model, "category", string(msg.StopDetails.Category), "explanation", msg.StopDetails.Explanation)
		case anthropic.BetaStopReasonMaxTokens:
			return Answer{}, errors.New(TagAnswerCut, "the answer was cut at its length limit", "model", answer.Model, "maxTokens", MaxTokens)
		case anthropic.BetaStopReasonModelContextWindowExceeded:
			return Answer{}, errors.New(TagContextExceeded, "the question is larger than the model takes", "model", answer.Model)
		default:
			return Answer{}, errors.New(TagAnswerUnexpected, "the answer stopped for a reason Soft does not know", "model", answer.Model, "stopReason", string(msg.StopReason))
		}
	}
}

// send sends one request and reads its stream into a message.
func (c *Client) send(ctx context.Context, p anthropic.BetaMessageNewParams, started *func()) (anthropic.BetaMessage, error) {
	stream := c.api.Beta.Messages.NewStreaming(ctx, p)
	defer func() { _ = stream.Close() }() // the message is read or the error is the one that matters
	var msg anthropic.BetaMessage
	for stream.Next() {
		if *started != nil {
			(*started)()
			*started = nil
		}
		if err := msg.Accumulate(stream.Current()); err != nil {
			return msg, errors.NewErr(TagStreamInvalid, err).SetMetadata("model", c.model)
		}
	}
	err := stream.Err()
	if err == nil {
		return msg, nil
	}
	if ctx.Err() != nil {
		return msg, errors.NewErr(TagCancelled, ctx.Err()).SetMetadata("model", c.model)
	}
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return msg, errors.NewErr(TagNetworkFailed, err).SetMetadata("model", c.model)
	}
	meta := []any{"model", c.model, "status", apiErr.StatusCode, "requestID", apiErr.RequestID, "answer", cut(apiErr.RawJSON(), maxErrorBody)}
	switch {
	case apiErr.StatusCode == 401:
		return msg, errors.NewErr(TagKeyRefused, err).SetMetadata(meta...)
	case apiErr.StatusCode == 403:
		return msg, errors.NewErr(TagForbidden, err).SetMetadata(meta...)
	case apiErr.StatusCode == 404:
		return msg, errors.NewErr(TagModelUnknown, err).SetMetadata(meta...)
	case apiErr.StatusCode == 413:
		return msg, errors.NewErr(TagTooLarge, err).SetMetadata(meta...)
	case apiErr.StatusCode == 429:
		return msg, errors.NewErr(TagRateLimited, err).SetMetadata(meta...)
	case apiErr.StatusCode == 529:
		return msg, errors.NewErr(TagOverloaded, err).SetMetadata(meta...)
	case apiErr.StatusCode >= 500:
		return msg, errors.NewErr(TagServerFailed, err).SetMetadata(meta...)
	default: // the SDK gives an API error only for a status of 400 or more
		return msg, errors.NewErr(TagRequestRefused, err).SetMetadata(meta...)
	}
}

// cut keeps the first n bytes of s.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
