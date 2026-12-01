// Package zebra talks to the local zebrad JSON-RPC port.
package zebra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// DefaultURL is the host port published by docker-compose.yml.
const DefaultURL = "http://127.0.0.1:18232/"

// Client calls zebrad.
type Client struct {
	URL  string
	HTTP *http.Client
}

// New returns a client for the compose-published RPC port.
func New() *Client {
	return &Client{
		URL:  DefaultURL,
		HTTP: &http.Client{Timeout: 10 * time.Minute},
	}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// Height is the current block count. A fresh regtest chain is 0.
func (c *Client) Height(ctx context.Context) (int, error) {
	var height int
	if err := c.call(ctx, "getblockcount", nil, &height); err != nil {
		return 0, err
	}
	return height, nil
}

// Generate mines n blocks with Zebra's internal miner. n must be positive.
func (c *Client) Generate(ctx context.Context, n int) error {
	if n <= 0 {
		return fmt.Errorf("block count must be positive")
	}
	const chunk = 50
	left := n
	for left > 0 {
		nblocks := left
		if nblocks > chunk {
			nblocks = chunk
		}
		// The result is a list of block hashes. The shape is only checked for errors.
		var mined json.RawMessage
		if err := c.call(ctx, "generate", []any{nblocks}, &mined); err != nil {
			return err
		}
		left -= nblocks
	}
	return nil
}

func (c *Client) call(ctx context.Context, method string, params []any, dest any) error {
	if params == nil {
		params = []any{}
	}
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "1.0",
		ID:      "stressnet",
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("zebra rpc: %w", err)
	}
	defer resp.Body.Close()

	var decoded rpcResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return fmt.Errorf("zebra rpc %s: %w", method, err)
	}
	if decoded.Error != nil {
		return fmt.Errorf("zebra %s: %s", method, decoded.Error.Message)
	}
	if dest == nil {
		return nil
	}
	if len(decoded.Result) == 0 || string(decoded.Result) == "null" {
		return fmt.Errorf("zebra %s: empty result", method)
	}
	if err := json.Unmarshal(decoded.Result, dest); err != nil {
		return fmt.Errorf("zebra %s: %w", method, err)
	}
	return nil
}
