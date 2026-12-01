// Package faucet is the local zkool_graphql wallet that spends coinbase.
package faucet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
)

// DefaultURL is the GraphQL endpoint published by docker-compose.yml.
const DefaultURL = "http://127.0.0.1:8000/graphql"

// MinerSeed is the public regtest mnemonic zkool2's own wallet workflow mines to.
// The matching transparent address is baked into docker/zebra.toml.
const MinerSeed = "burger voice warrior danger satoshi you solid atom elite alcohol category layer able debate culture talk tissue language hip surge fiction paddle stove voyage"

// MinerAccount is the faucet account name created on a new chain.
const MinerAccount = "miner"

// MinerAddress is the transparent regtest address for MinerSeed.
// Zebra pays coinbase here. It matches docker/zebra.toml.
const MinerAddress = "tmQ1BiNRfsvT6eMkJ5n7nMZsbz1PGwCs1Zs"

// CoinbaseMaturity is the number of confirmations before a coinbase can be spent.
const CoinbaseMaturity = 100

// Client calls zkool_graphql.
type Client struct {
	URL  string
	HTTP *http.Client
}

// New returns a client for the compose-published faucet.
func New() *Client {
	return &Client{
		URL:  DefaultURL,
		HTTP: &http.Client{Timeout: 10 * time.Minute},
	}
}

type graphResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type account struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Note is one wallet note as returned by notesByAccount.
type Note struct {
	ID     int       `json:"id"`
	Height int       `json:"height"`
	Value  zecAmount `json:"value"`
}

// zecAmount accepts either a JSON string or a JSON number.
type zecAmount string

func (z *zecAmount) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || string(b) == "null" {
		*z = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*z = zecAmount(s)
		return nil
	}
	*z = zecAmount(b)
	return nil
}

func (z zecAmount) Float() (*big.Float, error) {
	f, ok := new(big.Float).SetPrec(128).SetString(string(z))
	if !ok {
		return nil, fmt.Errorf("bad ZEC amount %q", string(z))
	}
	return f, nil
}

// MinerID returns the faucet account id, or 0 when it has not been created.
func (c *Client) MinerID(ctx context.Context) (int, error) {
	var data struct {
		Accounts []account `json:"accounts"`
	}
	if err := c.query(ctx, `query { accounts { id name } }`, nil, &data); err != nil {
		return 0, err
	}
	for _, acct := range data.Accounts {
		if acct.Name == MinerAccount {
			return acct.ID, nil
		}
	}
	return 0, nil
}

// EnsureMiner imports the faucet seed when the account is missing.
func (c *Client) EnsureMiner(ctx context.Context) (int, error) {
	id, err := c.MinerID(ctx)
	if err != nil {
		return 0, err
	}
	if id != 0 {
		return id, nil
	}
	var data struct {
		CreateAccount int `json:"createAccount"`
	}
	vars := map[string]any{
		"account": map[string]any{
			"name":   MinerAccount,
			"key":    MinerSeed,
			"aindex": 0,
			// zkool treats birth as already scanned, so 0 includes the
			// coinbase in block 1. 1 would skip that block.
			"birth":       0,
			"useInternal": false,
		},
	}
	query := `mutation CreateAccount($account: NewAccount!) { createAccount(newAccount: $account) }`
	if err := c.query(ctx, query, vars, &data); err != nil {
		return 0, err
	}
	if data.CreateAccount == 0 {
		return 0, fmt.Errorf("faucet did not return an account id")
	}
	return data.CreateAccount, nil
}

// Sync scans the chain for the account.
func (c *Client) Sync(ctx context.Context, id int) error {
	var data struct {
		SynchronizeAccount int `json:"synchronizeAccount"`
	}
	query := `mutation Synchronize($id: Int!) { synchronizeAccount(idAccount: $id) }`
	return c.query(ctx, query, map[string]any{"id": id}, &data)
}

// Pay sends amountZEC from the faucet. confirmations selects notes old enough to spend.
// The faucet pays the fee, so the recipient receives amountZEC.
func (c *Client) Pay(ctx context.Context, id int, address, amountZEC string, confirmations int) (string, error) {
	var data struct {
		Pay string `json:"pay"`
	}
	query := `mutation Pay($id: Int!, $payment: Payment!) { pay(idAccount: $id, payment: $payment) }`
	vars := map[string]any{
		"id": id,
		"payment": map[string]any{
			"recipients": []map[string]string{
				{"address": address, "amount": amountZEC},
			},
			"recipientPaysFee": false,
			"confirmations":    confirmations,
		},
	}
	if err := c.query(ctx, query, vars, &data); err != nil {
		return "", err
	}
	if data.Pay == "" {
		return "", fmt.Errorf("faucet pay returned an empty txid")
	}
	return data.Pay, nil
}

// Notes lists notes for an account.
func (c *Client) Notes(ctx context.Context, id int) ([]Note, error) {
	var data struct {
		Notes []Note `json:"notesByAccount"`
	}
	query := `query NotesByAccount($id: Int!) { notesByAccount(idAccount: $id) { id height value } }`
	if err := c.query(ctx, query, map[string]any{"id": id}, &data); err != nil {
		return nil, err
	}
	return data.Notes, nil
}

// Height is the chain height zkool sees through lightwalletd.
func (c *Client) Height(ctx context.Context) (int, error) {
	var data struct {
		CurrentHeight int `json:"currentHeight"`
	}
	if err := c.query(ctx, `query { currentHeight }`, nil, &data); err != nil {
		return 0, err
	}
	return data.CurrentHeight, nil
}

// SumZEC sums every note, including coinbase that is not yet spendable.
func SumZEC(notes []Note) (string, error) {
	return sumNotes(notes, func(Note) bool { return true })
}

// MatureZEC sums note values that have at least maturity confirmations.
func MatureZEC(chainHeight, maturity int, notes []Note) (string, error) {
	return sumNotes(notes, func(note Note) bool {
		return IsMature(note.Height, chainHeight, maturity)
	})
}

func sumNotes(notes []Note, include func(Note) bool) (string, error) {
	sum := new(big.Float).SetPrec(128)
	for _, note := range notes {
		if !include(note) {
			continue
		}
		value, err := note.Value.Float()
		if err != nil {
			return "", err
		}
		sum.Add(sum, value)
	}
	return formatZEC(sum), nil
}

// IsMature reports whether a note mined at noteHeight can be spent at chainHeight.
func IsMature(noteHeight, chainHeight, maturity int) bool {
	return chainHeight-noteHeight >= maturity
}

func formatZEC(sum *big.Float) string {
	text := sum.Text('f', 8)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" || text == "-" {
		text = "0"
	}
	return text + " ZEC"
}

func (c *Client) query(ctx context.Context, query string, vars map[string]any, dest any) error {
	payload := map[string]any{"query": query}
	if vars != nil {
		payload["variables"] = vars
	}
	body, err := json.Marshal(payload)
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
		return fmt.Errorf("faucet: %w", err)
	}
	defer resp.Body.Close()

	var decoded graphResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return fmt.Errorf("faucet: %w", err)
	}
	if len(decoded.Errors) > 0 {
		parts := make([]string, 0, len(decoded.Errors))
		for _, item := range decoded.Errors {
			parts = append(parts, item.Message)
		}
		return fmt.Errorf("faucet: %s", strings.Join(parts, "; "))
	}
	if dest == nil {
		return nil
	}
	if len(decoded.Data) == 0 || string(decoded.Data) == "null" {
		return fmt.Errorf("faucet: empty data")
	}
	if err := json.Unmarshal(decoded.Data, dest); err != nil {
		return fmt.Errorf("faucet: %w", err)
	}
	return nil
}
