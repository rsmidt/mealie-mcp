package server

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"golang.org/x/time/rate"

	"github.com/rsmidt/mealie-mcp/internal/auth"
	"github.com/rsmidt/mealie-mcp/internal/tools"
)

const (
	callsPerSecond = 5
	callBurst      = 30
)

var (
	toolCalls = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "mealie_mcp_tool_calls_total",
		Help: "Tool calls, by tool and outcome (ok, error, input_required, forbidden, rate_limited).",
	}, []string{"tool", "outcome"})
	toolDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "mealie_mcp_tool_call_duration_seconds",
		Help:    "Tool call latency, including the Mealie API requests.",
		Buckets: prometheus.DefBuckets,
	}, []string{"tool"})
)

var errRateLimited = errors.New("rate limit exceeded, retry in a few seconds")

// observe logs and measures tool calls and enforces the per-user rate limit.
func observe(log *slog.Logger, lim *limiter) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok {
				return next(ctx, method, req)
			}
			token := tokenInfo(req)
			attrs := []any{"tool", truncate(call.Params.Name, 64), "sub", token.UserID, "email", token.Extra["email"], "client_id", token.Extra["client_id"]}
			write := tools.IsWrite(call.Params.Name)
			if write {
				attrs = append(attrs, "arguments", truncate(string(call.Params.Arguments), 16<<10))
				if !slices.Contains(token.Scopes, auth.ScopeWrite) {
					toolCalls.WithLabelValues(call.Params.Name, "forbidden").Inc()
					log.Warn("tool call without write scope", attrs...)
					res := &mcp.CallToolResult{}
					res.SetError(errors.New("this tool requires the " + auth.ScopeWrite + " scope"))
					return res, nil
				}
			}

			// The tool name is not validated yet, so it must not become a metric label here.
			if !lim.allow(token.UserID) {
				toolCalls.WithLabelValues("-", "rate_limited").Inc()
				log.Warn("tool call rate limited", attrs...)
				res := &mcp.CallToolResult{}
				res.SetError(errRateLimited)
				return res, nil
			}

			start := time.Now()
			res, err := next(ctx, method, req)
			elapsed := time.Since(start)
			if err != nil {
				log.Warn("tool call rejected", append(attrs, "err", err)...)
				return res, err
			}

			outcome := "ok"
			if r, ok := res.(*mcp.CallToolResult); ok && r.IsError {
				outcome = "error"
				attrs = append(attrs, "err", errorText(r))
			} else if ok && len(r.InputRequests) > 0 {
				outcome = "input_required"
			}
			toolCalls.WithLabelValues(call.Params.Name, outcome).Inc()
			toolDuration.WithLabelValues(call.Params.Name).Observe(elapsed.Seconds())
			log.Info("tool call", append(attrs, "outcome", outcome, "duration_ms", elapsed.Milliseconds())...)
			return res, nil
		}
	}
}

func tokenInfo(req mcp.Request) *sdkauth.TokenInfo {
	if extra := req.GetExtra(); extra != nil && extra.TokenInfo != nil {
		return extra.TokenInfo
	}
	return &sdkauth.TokenInfo{}
}

func errorText(r *mcp.CallToolResult) string {
	for _, c := range r.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			return truncate(t.Text, 512)
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// ponytail: one limiter per subject, never evicted; fine for a household, add an LRU if users number in the thousands.
type limiter struct {
	mu    sync.Mutex
	users map[string]*rate.Limiter
}

func newLimiter() *limiter {
	return &limiter{users: map[string]*rate.Limiter{}}
}

func (l *limiter) allow(subject string) bool {
	l.mu.Lock()
	lim, ok := l.users[subject]
	if !ok {
		lim = rate.NewLimiter(callsPerSecond, callBurst)
		l.users[subject] = lim
	}
	l.mu.Unlock()
	return lim.Allow()
}
