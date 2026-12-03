package mcpserver

import (
	"context"
	"io"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// replyFirst wraps a transport so that the end of the input waits for every request read so far to
// get its reply. The SDK cancels the requests in flight at the end of the input, and a cancelled
// request writes no reply: a client that pipes its requests and closes stdin would get nothing.
//
// The wrapper hides two things of the SDK's own connection: the negotiated protocol version
// (serverSessionUpdated, which only decides whether a batch is accepted) is not passed on, and
// DropResponse (the reply to a request that the client cancelled) is passed on by type assertion.
type replyFirst struct{ mcp.Transport }

func (t replyFirst) Connect(ctx context.Context) (mcp.Connection, error) {
	c, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	d := &replyFirstConn{Connection: c, pending: map[jsonrpc.ID]struct{}{}}
	d.idle = sync.NewCond(&d.mu)
	return d, nil
}

type replyFirstConn struct {
	mcp.Connection
	mu      sync.Mutex
	idle    *sync.Cond
	pending map[jsonrpc.ID]struct{} // IDs of the requests read that have no reply written yet
	closed  bool
}

func (c *replyFirstConn) Read(ctx context.Context) (jsonrpc.Message, error) {
	msg, err := c.Connection.Read(ctx)
	if err == io.EOF {
		c.mu.Lock()
		for len(c.pending) > 0 && !c.closed {
			c.idle.Wait()
		}
		c.mu.Unlock()
	} else if req, ok := msg.(*jsonrpc.Request); ok && req.IsCall() {
		c.mu.Lock()
		c.pending[req.ID] = struct{}{}
		c.mu.Unlock()
	}
	return msg, err
}

// Write forgets the request of a reply even when the write fails: a reply that cannot be written
// must not hold the end of the input.
func (c *replyFirstConn) Write(ctx context.Context, msg jsonrpc.Message) error {
	err := c.Connection.Write(ctx, msg)
	if resp, ok := msg.(*jsonrpc.Response); ok {
		c.mu.Lock()
		delete(c.pending, resp.ID)
		c.mu.Unlock()
		c.idle.Broadcast()
	}
	return err
}

// Close releases a Read that waits for replies.
func (c *replyFirstConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.idle.Broadcast()
	return c.Connection.Close()
}

func (c *replyFirstConn) DropResponse(id jsonrpc.ID) {
	if d, ok := c.Connection.(interface{ DropResponse(jsonrpc.ID) }); ok {
		d.DropResponse(id)
	}
}
