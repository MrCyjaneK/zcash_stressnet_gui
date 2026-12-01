package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	g "github.com/AllenDang/giu"
	"github.com/mrcyjanek/zcash_stressnet/internal/faucet"
	"github.com/mrcyjanek/zcash_stressnet/internal/stack"
	"github.com/mrcyjanek/zcash_stressnet/internal/stressnet"
)

type app struct {
	net *stressnet.Network

	busy atomic.Bool

	mu      sync.Mutex
	message string
	snap    stressnet.Snapshot

	mineCount string
	amount    string
	address   string
}

func main() {
	root, err := stack.FindRoot()
	if err != nil {
		log.Fatal(err)
	}
	a := &app{
		net:     stressnet.New(root),
		message: "Idle.",
		snap: stressnet.Snapshot{
			Height: -1,
			Mature: "—",
			Total:  "—",
			Pool:   "—",
		},
		mineCount: "10",
		amount:    "1",
	}

	wnd := g.NewMasterWindow("Zcash stressnet", 760, 860, 0)
	go a.poll()
	wnd.Run(a.loop)
}

func (a *app) loop() {
	snap, message := a.view()
	height := "—"
	ironwood := "unknown"
	pool := snap.Pool
	state := "stopped"
	if snap.Running {
		state = "running"
	}
	if snap.Known {
		height = fmt.Sprintf("%d", snap.Height)
		if snap.Ironwood {
			ironwood = "active"
		} else {
			ironwood = fmt.Sprintf("inactive until height %d", stressnet.IronwoodHeight)
		}
	}

	g.SingleWindow().Layout(
		g.Label("Faucet"),
		g.Label("Spendable balance: "+snap.Mature),
		g.Label("Total balance: "+snap.Total),
		g.Label("From: "+faucet.MinerAddress),
		g.Row(
			g.Label("Amount"),
			g.InputText(&a.amount).Size(160),
			g.Label("ZEC"),
			a.button("Send", a.send),
		),
		g.Row(
			g.Label("To"),
			g.InputText(&a.address).Size(520).Hint("Cake Wallet address"),
		),
		g.Label("A shielded send lands in "+pool+". The faucet pays the fee."),
		g.Separator(),
		g.Label("Stack: "+state+"    Height: "+height+"    Ironwood: "+ironwood),
		g.Row(
			a.button("Create", a.create),
			a.button("Start", a.start),
			a.button("Stop", a.stop),
			a.button("Reset", a.askReset),
			a.button("Activate Ironwood", a.activate),
		),
		g.Row(
			g.Label("Blocks"),
			g.InputText(&a.mineCount).Size(80),
			a.button("Mine", a.mine),
		),
		g.Separator(),
		g.Label("Cake Wallet: Regtest, SSL off, 127.0.0.1:9067 (emulator 10.0.2.2:9067)").Wrapped(true),
		g.InputTextMultiline(&message).Size(720, 240).Flags(g.InputTextFlagsReadOnly).AutoScrollToBottom(true),
		g.PopupModal("Reset stressnet?").Layout(
			g.Label("This deletes the chain, lightwalletd cache, and faucet wallet,"),
			g.Label("then starts an empty chain. Mine blocks yourself."),
			g.Label("Cake Wallet needs a new regtest wallet, or a rescan from birthday 0."),
			g.Row(
				g.Button("Reset").OnClick(func() {
					g.CloseCurrentPopup()
					a.reset()
				}),
				g.Button("Cancel").OnClick(func() { g.CloseCurrentPopup() }),
			),
		),
	)
}

func (a *app) button(label string, fn func()) g.Widget {
	return g.Button(label).Disabled(a.busy.Load()).OnClick(fn)
}

func (a *app) view() (stressnet.Snapshot, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	message := a.message
	return a.snap, message
}

func (a *app) setMessage(text string) {
	a.mu.Lock()
	a.message = text
	a.mu.Unlock()
	a.redraw()
}

// redraw asks giu to paint again. The poller can run before the window context exists.
func (a *app) redraw() {
	if g.Context == nil {
		return
	}
	g.Update()
}

func (a *app) poll() {
	a.refresh()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if a.busy.Load() {
			continue
		}
		a.refresh()
	}
}

func (a *app) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	snap := a.net.Snapshot(ctx)
	cancel()
	a.mu.Lock()
	a.snap = snap
	a.mu.Unlock()
	a.redraw()
}

func (a *app) run(start string, fn func(context.Context, stressnet.Progress) (string, error)) {
	if !a.busy.CompareAndSwap(false, true) {
		return
	}
	a.setMessage(start)
	go func() {
		defer a.busy.Store(false)
		msg, err := fn(context.Background(), a.setMessage)
		if err != nil {
			a.setMessage(err.Error())
		} else if msg != "" {
			a.setMessage(msg)
		}
		a.refresh()
	}()
}

func (a *app) create() {
	a.run("Creating...", a.net.Create)
}

func (a *app) start() {
	a.run("Starting...", a.net.Start)
}

func (a *app) stop() {
	a.run("Stopping...", a.net.Stop)
}

func (a *app) askReset() {
	if a.busy.Load() {
		return
	}
	g.OpenPopup("Reset stressnet?")
}

func (a *app) reset() {
	a.run("Resetting...", a.net.Reset)
}

func (a *app) mine() {
	count := a.mineCount
	a.run("Mining...", func(ctx context.Context, progress stressnet.Progress) (string, error) {
		return a.net.Mine(ctx, count, progress)
	})
}

func (a *app) send() {
	address := a.address
	amount := a.amount
	a.run("Sending...", func(ctx context.Context, progress stressnet.Progress) (string, error) {
		return a.net.Send(ctx, address, amount, progress)
	})
}

func (a *app) activate() {
	a.run("Activating Ironwood...", a.net.ActivateIronwood)
}
