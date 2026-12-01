# zcash_stressnet

A small window that runs a personal Zcash regtest in Docker. It matches the network Cake Wallet uses for regtest: Zebra, plaintext lightwalletd, and Ironwood (NU6.3) at height 250.

Cake Wallet is not modified. Point a Regtest wallet at this node.

## What you need

- Docker with Compose v2
- A desktop session, plus a C compiler and OpenGL headers, to build the window (`gcc`, `libgl1-mesa-dev`, `xorg-dev`, `pkg-config` on Debian or Ubuntu)

## Run

giu's C bindings treat C `char` as signed. ARM's default `char` is unsigned, so the flag below is required there and harmless on x86.

Linux ARM also has no prebuilt giu library. Build it once (needs `cmake`, `g++`, and the X11/OpenGL headers):

```bash
./scripts/build-gui-libs.sh
```

Then:

```bash
CGO_CFLAGS=-fsigned-char go run .
```

The first **Create** or **Start** builds three images. Zebra `v6.2.1` (with its internal miner) and zkool2 `cb3e96f10e58a8fc8632b40636a0c64aa21fb653` are compiled from source, so that build takes a long time. The log pane shows the Docker build output while it runs. Later starts reuse the images.

| Button | What it does |
| --- | --- |
| Create | Starts an empty chain and imports the faucet. Does not mine. Refuses to run when a chain already exists. |
| Start | Starts the containers. Chain data stays. Does not mine. |
| Stop | Stops the containers. Chain data stays. |
| Reset | Asks first, then deletes the chain, lightwalletd cache, and faucet wallet, and creates an empty chain again. Images stay. Does not mine. |
| Mine | Mines the number of blocks in the box. Coinbase pays the local faucet. |
| Send | Sends ZEC from mature faucet funds to a Cake Wallet address, then mines one confirmation. The faucet pays the fee. |
| Activate Ironwood | Mines until height 270. NU6.3 turns on at 250, and the extra blocks give Cake Wallet room to confirm migration transactions. |

Nothing mines until you press **Mine** or **Activate Ironwood**. Coinbase needs 100 confirmations before the faucet can spend it. Below height 250 a shielded send lands in Orchard, which is the note Cake Wallet migrates after Ironwood activates. At height 250 and above a send lands in Ironwood. Cake Wallet itself moves Orchard notes (at least 0.005 ZEC) once Ironwood is active. Mine a few more blocks if a migration is still in progress.

After **Reset**, the old chain is gone. Cake Wallet needs a new regtest wallet, or a rescan from birthday 0.

## Cake Wallet

- Network: **Regtest**
- SSL: **off**
- Desktop node: `127.0.0.1:9067`
- Android emulator: `10.0.2.2:9067` (Cake Wallet's regtest default)

## Chain

- Zebra RPC is only on `127.0.0.1:18232`. The window uses it to mine.
- lightwalletd is plaintext on port `9067`, which is what Cake Wallet's regtest setting expects.
- The faucet is zkool's GraphQL wallet on `127.0.0.1:8000`. Its seed is the public regtest mnemonic from zkool2's wallet workflow (`burger voice warrior ...`). It is not a secret. Coinbase is paid to `tmQ1BiNRfsvT6eMkJ5n7nMZsbz1PGwCs1Zs`, the transparent address for that seed.
- The first faucet start downloads Sapling proving parameters into the faucet volume.

Logs: `docker compose logs -f`
