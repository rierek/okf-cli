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
type replyFirst struct{ mcp.Transport }

func (t replyFirst) Connect(ctx context.Context) (mcp.Connection, error) {
	c, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	d := &replyFirstConn{Connection: c}
	d.idle = sync.NewCond(&d.mu)
	return d, nil
}

type replyFirstConn struct {
	mcp.Connection
	mu      sync.Mutex
	idle    *sync.Cond
	pending int // requests read that have no reply written yet
}

func (c *replyFirstConn) Read(ctx context.Context) (jsonrpc.Message, error) {
	msg, err := c.Connection.Read(ctx)
	if err == io.EOF {
		c.mu.Lock()
		for c.pending > 0 {
			c.idle.Wait()
		}
		c.mu.Unlock()
	} else if req, ok := msg.(*jsonrpc.Request); ok && req.IsCall() {
		c.mu.Lock()
		c.pending++
		c.mu.Unlock()
	}
	return msg, err
}

func (c *replyFirstConn) Write(ctx context.Context, msg jsonrpc.Message) error {
	err := c.Connection.Write(ctx, msg)
	if _, ok := msg.(*jsonrpc.Response); ok {
		c.mu.Lock()
		c.pending--
		c.mu.Unlock()
		c.idle.Broadcast()
	}
	return err
}
