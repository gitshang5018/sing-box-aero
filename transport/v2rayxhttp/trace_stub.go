package v2rayxhttp

import (
	"context"
	"net/http"
)

// xhttpTrace is a no-op stand-in for sing-box-lx's connection-test tracing
// (its common/lxtrace package was not ported to this fork; see FORK.md).
// Every method is nil-safe and traceDial always returns nil, so the dial
// paths behave exactly as lx does without a trace attached.
type xhttpTrace struct{}

func (c *Client) traceDial(ctx context.Context) *xhttpTrace {
	return nil
}

func (t *xhttpTrace) end(err error) {}

func (t *xhttpTrace) response(response *http.Response, err error) {}

func (t *xhttpTrace) requestContext(parent context.Context) context.Context {
	return parent
}

// acquire takes the pooled connection for one dial (lx without a trace:
// c.xmux.getContext).
func (t *xhttpTrace) acquire(ctx context.Context, c *Client) (*xmuxClient, error) {
	return c.xmux.getContext(ctx)
}
