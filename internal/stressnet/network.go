// Package stressnet creates, mines, funds, and resets the local regtest.
package stressnet

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mrcyjanek/zcash_stressnet/internal/faucet"
	"github.com/mrcyjanek/zcash_stressnet/internal/stack"
	"github.com/mrcyjanek/zcash_stressnet/internal/zebra"
)

const (
	// IronwoodHeight is NU6.3 activation, matching Cake Wallet's regtest constant.
	IronwoodHeight = 250
	// PostIronwoodHeadroom gives Cake Wallet blocks to confirm migration transactions.
	PostIronwoodHeadroom = 20
)

// ErrChainExists is returned by Create when this machine already has a chain.
var ErrChainExists = errors.New("a chain already exists; use Reset to delete it and start over")

// Progress reports a step to the UI.
type Progress func(string)

// Snapshot is the status shown in the window.
type Snapshot struct {
	Running  bool
	Height   int
	Known    bool
	Ironwood bool
	Mature   string
	Total    string
	Pool     string
}

// Network drives compose, zebrad, and the faucet together.
type Network struct {
	Stack  stack.Stack
	Zebra  *zebra.Client
	Faucet *faucet.Client

	mu sync.Mutex
}

// New returns a network rooted at the compose project directory.
func New(root string) *Network {
	return &Network{
		Stack:  stack.Stack{Root: root},
		Zebra:  zebra.New(),
		Faucet: faucet.New(),
	}
}

// IronwoodTarget is the height Activate mines to.
func IronwoodTarget() int {
	return IronwoodHeight + PostIronwoodHeadroom
}

// Create starts an empty chain and imports the faucet. It does not mine.
func (n *Network) Create(ctx context.Context, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.create(ctx, progress)
}

func (n *Network) create(ctx context.Context, progress Progress) (string, error) {
	running, err := n.Stack.ServiceRunning(ctx, "zebra")
	if err != nil {
		return "", err
	}
	if err := n.Stack.EnsureImages(ctx, progress); err != nil {
		return "", err
	}
	say(progress, "Starting Zebra, lightwalletd, and the faucet...")
	if err := n.Stack.Up(ctx); err != nil {
		return "", err
	}
	say(progress, "Waiting for Zebra...")
	height, err := n.waitZebra(ctx)
	if err != nil {
		return "", err
	}
	if height > 0 {
		if !running {
			_ = n.Stack.Stop(ctx)
		}
		return "", fmt.Errorf("%w (height %d)", ErrChainExists, height)
	}
	say(progress, "Waiting for the faucet...")
	if err := n.waitFaucet(ctx); err != nil {
		return "", err
	}
	if _, err := n.Faucet.EnsureMiner(ctx); err != nil {
		return "", err
	}
	return fmt.Sprintf("Created an empty chain. Mine blocks when you want them. Ironwood activates at %d.", IronwoodHeight), nil
}

// Start brings the existing stack up without mining.
func (n *Network) Start(ctx context.Context, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.Stack.EnsureImages(ctx, progress); err != nil {
		return "", err
	}
	say(progress, "Starting...")
	if err := n.Stack.Up(ctx); err != nil {
		return "", err
	}
	return "Started. Chain data is unchanged.", nil
}

// Stop stops containers and leaves volumes in place.
func (n *Network) Stop(ctx context.Context, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	say(progress, "Stopping...")
	if err := n.Stack.Stop(ctx); err != nil {
		return "", err
	}
	return "Stopped. Chain data is still there.", nil
}

// Reset deletes chain data and creates a fresh pre-Ironwood network.
func (n *Network) Reset(ctx context.Context, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	say(progress, "Deleting the chain, lightwalletd cache, and faucet wallet...")
	if err := n.Stack.Down(ctx); err != nil {
		return "", err
	}
	msg, err := n.create(ctx, progress)
	if err != nil {
		return "", err
	}
	return "Reset complete. " + msg, nil
}

// Mine generates the requested number of blocks.
func (n *Network) Mine(ctx context.Context, countText string, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	count, err := parseCount(countText)
	if err != nil {
		return "", err
	}
	if _, err := n.Faucet.EnsureMiner(ctx); err != nil {
		return "", err
	}
	say(progress, fmt.Sprintf("Mining %d block(s)...", count))
	if err := n.Zebra.Generate(ctx, count); err != nil {
		return "", err
	}
	height, err := n.Zebra.Height(ctx)
	if err != nil {
		return fmt.Sprintf("Mined %d block(s).", count), nil
	}
	return fmt.Sprintf("Mined %d block(s). Height is now %d.", count, height), nil
}

// ActivateIronwood mines through NU6.3 plus a few blocks for migration transactions.
func (n *Network) ActivateIronwood(ctx context.Context, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	height, err := n.Zebra.Height(ctx)
	if err != nil {
		return "", err
	}
	target := IronwoodTarget()
	if height >= target {
		return fmt.Sprintf("Ironwood is already active. Height is %d.", height), nil
	}
	say(progress, fmt.Sprintf("Mining from %d to %d so Ironwood is active...", height, target))
	if err := n.mineTo(ctx, target, progress); err != nil {
		return "", err
	}
	return fmt.Sprintf("Ironwood is active. Height is %d. Cake Wallet migrates Orchard notes as new blocks arrive; mine more if it is still migrating.", target), nil
}

// Send pays a Cake Wallet address from mature faucet notes and mines one confirmation.
func (n *Network) Send(ctx context.Context, address, amount string, progress Progress) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	address = strings.TrimSpace(address)
	if address == "" {
		return "", fmt.Errorf("enter a Cake Wallet address")
	}
	amount, err := parseAmount(amount)
	if err != nil {
		return "", err
	}
	say(progress, "Syncing the faucet...")
	id, err := n.Faucet.EnsureMiner(ctx)
	if err != nil {
		return "", err
	}
	if err := n.Faucet.Sync(ctx, id); err != nil {
		return "", err
	}
	height, err := n.Zebra.Height(ctx)
	if err != nil {
		return "", err
	}
	pool := ReceivePool(height)
	say(progress, fmt.Sprintf("Sending %s ZEC into %s...", amount, pool))
	txid, err := n.Faucet.Pay(ctx, id, address, amount, faucet.CoinbaseMaturity)
	if err != nil {
		return "", err
	}
	say(progress, "Mining a confirmation...")
	if err := n.Zebra.Generate(ctx, 1); err != nil {
		return "", fmt.Errorf("sent %s but mining the confirmation failed: %w", txid, err)
	}
	return fmt.Sprintf("Sent %s and mined a confirmation. This payment lands in %s.", txid, pool), nil
}

// Snapshot reads height and mature faucet funds. It is safe to call when the stack is down.
func (n *Network) Snapshot(ctx context.Context) Snapshot {
	n.mu.Lock()
	defer n.mu.Unlock()
	snap := Snapshot{Height: -1, Mature: "—", Total: "—", Pool: "—"}
	running, err := n.Stack.ServiceRunning(ctx, "zebra")
	if err != nil || !running {
		return snap
	}
	snap.Running = true
	height, err := n.Zebra.Height(ctx)
	if err != nil {
		snap.Mature = "unavailable"
		snap.Total = "unavailable"
		return snap
	}
	snap.Known = true
	snap.Height = height
	snap.Ironwood = height >= IronwoodHeight
	snap.Pool = ReceivePool(height)

	faucetUp, err := n.Stack.ServiceRunning(ctx, "faucet")
	if err != nil || !faucetUp {
		snap.Mature = "unavailable"
		snap.Total = "unavailable"
		return snap
	}
	// Coinbase is already on MinerAddress. The balance stays empty until this
	// wallet imports that seed and scans the transparent outputs.
	id, err := n.Faucet.EnsureMiner(ctx)
	if err != nil || id == 0 {
		snap.Mature = "unavailable"
		snap.Total = "unavailable"
		return snap
	}
	if err := n.Faucet.Sync(ctx, id); err != nil {
		snap.Mature = "unavailable"
		snap.Total = "unavailable"
		return snap
	}
	notes, err := n.Faucet.Notes(ctx, id)
	if err != nil {
		snap.Mature = "unavailable"
		snap.Total = "unavailable"
		return snap
	}
	mature, err := faucet.MatureZEC(height, faucet.CoinbaseMaturity, notes)
	if err != nil {
		snap.Mature = "unavailable"
		snap.Total = "unavailable"
		return snap
	}
	total, err := faucet.SumZEC(notes)
	if err != nil {
		snap.Mature = mature
		snap.Total = "unavailable"
		return snap
	}
	snap.Mature = mature
	snap.Total = total
	return snap
}

// ReceivePool is where a shielded payment lands at this height.
func ReceivePool(height int) string {
	if height >= IronwoodHeight {
		return "Ironwood"
	}
	return "Orchard"
}

func (n *Network) mineTo(ctx context.Context, target int, progress Progress) error {
	height, err := n.Zebra.Height(ctx)
	if err != nil {
		return err
	}
	if height >= target {
		return nil
	}
	say(progress, fmt.Sprintf("Mining %d block(s), height %d to %d...", target-height, height, target))
	return n.Zebra.Generate(ctx, target-height)
}

func (n *Network) waitZebra(ctx context.Context) (int, error) {
	deadline, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var last error
	for {
		height, err := n.Zebra.Height(deadline)
		if err == nil {
			return height, nil
		}
		last = err
		if err := sleep(deadline, 2*time.Second); err != nil {
			return 0, fmt.Errorf("zebra did not answer: %w", last)
		}
	}
}

func (n *Network) waitFaucet(ctx context.Context) error {
	deadline, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	var last error
	for {
		_, err := n.Faucet.Height(deadline)
		if err == nil {
			return nil
		}
		last = err
		if err := sleep(deadline, 2*time.Second); err != nil {
			return fmt.Errorf("faucet did not answer (it downloads Sapling parameters on first start): %w", last)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func say(progress Progress, text string) {
	if progress != nil {
		progress(text)
	}
}

func parseCount(text string) (int, error) {
	text = strings.TrimSpace(text)
	n, err := strconv.Atoi(text)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("block count must be a positive whole number")
	}
	if n > 100000 {
		return 0, fmt.Errorf("block count is too large")
	}
	return n, nil
}

func parseAmount(text string) (string, error) {
	text = strings.TrimSpace(text)
	value, ok := new(big.Float).SetPrec(128).SetString(text)
	if !ok || value.Sign() <= 0 {
		return "", fmt.Errorf("amount must be a positive number of ZEC")
	}
	return text, nil
}
