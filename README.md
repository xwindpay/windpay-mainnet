# Windpay Node (mainnet)

The Go client for the **Windpay** blockchain. A fork of
[bnb-chain/bsc](https://github.com/bnb-chain/bsc), which is itself a fork of
[go-ethereum](https://github.com/ethereum/go-ethereum).

Windpay runs Parlia — stake-based proof of authority with BLS fast finality.

> **This is the mainnet build.** It carries the production
> `BreatheBlockInterval` of 1 day and the mainnet fork schedule. The testnet
> client is a separate repository (`windpay-testnet`) with a 10-minute
> breathe interval. The two are not interchangeable, and a node built from the
> wrong one will not follow this chain.

## Networks

| | Mainnet |
|---|---|
| Chain ID | 5552020 |
| Native currency | WIND, 18 decimals |
| Block time | 3 seconds |
| Epoch | 200 blocks |
| Breathe block | daily, 00:00 UTC |
| Minimum gas price | 476,190,476,191 wei (~476.19 gwei) |
| Block reward | none — validators earn gas fees only |
| Fee split | 50 % burned to `0x…dEaD`, 50 % to the sealing validator, fixed in code |
| RPC | https://rpc.windpay.org/rpc |
| WebSocket | wss://rpc.windpay.org/rpcws |
| Explorer | https://explorer.windpay.org |
| Documentation | https://explorer.windpay.org/docs/ |

The system-contract bytecode this client installs at its fork blocks is embedded
in `core/systemcontracts/`.

### The Clique fork

Windpay did not begin as a proof-of-stake chain. It ran **Clique** proof of
authority with 5-second blocks and converted to Parlia at block **817,034** on
2026-10-20. The chain was not reset: blocks before that height are still part of
history and were produced under the old rules.

`core/systemcontracts/windpay_fork.go` carries the system-contract bytecode
installed at that height, and `config/genesis.json` carries the fork schedule.
A node syncing from genesis replays both eras.

## Consensus rules and fork schedule

Windpay adds consensus rules to upstream Parlia. Each one starts at a block
recorded in `config/genesis.json`, so a node syncing from genesis replays every
era under the rules it was produced with.

| Block | Genesis key | Rule |
|---|---|---|
| 817,034 | `windpayForkBlock` | Clique proof of authority converted to Parlia DPoS |
| 1,174,000 | `windpayBurnLockBlock` | fee split fixed in code: 50 % burned, 50 % to the validator |
| 2,206,776 | `windpayWNSGuardBlock` | a sender needs an active Windpay name |
| 2,270,000 | `windpayBlocklistBlock` | account freezing becomes a consensus rule (freeze list v1) |
| 2,428,500 | `windpayPQBlock`, `windpayPQLockBlock` | ML-DSA type-5 transactions and the Key Registry |
| 2,463,500 | `windpayFreezeV2Block`, `windpayFreezeV2Contract` | freezing reads the WindPayAccountFreeze contract `0x2c59…4d1c` |

**Use the `config/genesis.json` in this repository, unmodified.** A genesis
without these keys produces a node that accepts blocks the network rejects
from the first fork block on.

### Required environment variables

Three rules read contract addresses from the environment, not from genesis.
Every node must set exactly these values:

| Variable | Value |
|---|---|
| `WINDPAY_WNS_GUARD_CONTRACT` | `0xf7a1902B181239C8Cf973ed487c8d33D3Fb4B1C3` |
| `WINDPAY_WNS_EMERGENCY` | `0x8e224b9634F6C1e6BE85eaf1904Be7840291e077` |
| `WINDPAY_PERMISSIONING_CONTRACT` | `0xE331898d7658B248be8BdCA7c52FE70515aAEA20` |

- `WINDPAY_WNS_GUARD_CONTRACT` and `WINDPAY_WNS_EMERGENCY` drive the name
  requirement for senders.
- `WINDPAY_PERMISSIONING_CONTRACT` is the freeze list used from block 2,270,000 to 2,463,499. Blocks in that range replay with it; from 2,463,500 the freeze contract comes from genesis (`windpayFreezeV2Contract`).

Every rule fails **open**. A node without the variables, or with no state for a
contract, allows the transaction. A node that only follows the chain therefore
still accepts every valid block. However, it also admits transactions into its
pool that every other node refuses. A **validator** without them produces blocks
the network rejects. Set them on every node.


## Build

    go run build/ci.go install -static ./cmd/geth
    go run build/ci.go install -static ./cmd/bootnode

Requires Go 1.25 — the go.mod of this fork needs it. A static build also needs
`g++`, not only `gcc`: Parlia links herumi/bls-eth-go-binary for fast-finality
BLS signatures, and static linking needs libstdc++.a, which only the g++ package
carries. Without it the link fails with "cannot find -lstdc++" several minutes
into the compile.

Container build, from this directory:

    docker build -t windpay/node:latest .

`make docker` does the same. The image builds geth in a `golang:1.26-alpine`
stage, then copies the binary into Alpine with `docker-entrypoint.sh` as its
entrypoint, running as an unprivileged `windpay` user with the chain data on a
volume at `/data` and 8545/8546/8547/30303 exposed.

`Dockerfile.windpay` is a second recipe. It builds the same `geth` into the
image layout Windpay's own nodes use: it runs as root, its entrypoint is `geth`
itself (no entrypoint script), and every setting is passed as a flag.

## Running a node

> **Read this first.** Windpay runs no public bootstrap nodes. A node built from
> this repository will start, report **0 peers** and never sync until you add a
> peer address you have been given. That is the network's configuration, not a
> fault in the build. See [Peering](#peering) below.

Everything a node needs besides the binary lives in `config/`:

| File | Purpose |
|---|---|
| `config/genesis.json` | Mainnet genesis, chain ID **5552020**, with every fork in the schedule above, from the Clique→Parlia fork at 817,034 to freeze v2 at 2,463,500. A node initialised from a different genesis will reject every block this network produces. |
| `config/config.toml` | Node settings, including the gas-price floor. `docker-entrypoint.sh` also reads `DataDir` out of it. |

### With Docker

```bash
docker build -t windpay/node:latest .

docker run -d --name windpay-node \
  -v $(pwd)/config:/windpay/config:ro \
  -v windpay-data:/data \
  -p 127.0.0.1:8545:8545 \
  -p 30303:30303 -p 30303:30303/udp \
  -e WINDPAY_WNS_GUARD_CONTRACT=0xf7a1902B181239C8Cf973ed487c8d33D3Fb4B1C3 \
  -e WINDPAY_WNS_EMERGENCY=0x8e224b9634F6C1e6BE85eaf1904Be7840291e077 \
  -e WINDPAY_PERMISSIONING_CONTRACT=0xE331898d7658B248be8BdCA7c52FE70515aAEA20 \
  windpay/node:latest \
    --networkid=5552020 \
    --syncmode=snap \
    --http --http.addr=0.0.0.0 --http.port=8545 \
    --http.api=eth,net,web3,parlia,txpool \
    --http.vhosts='*' \
    --miner.gasprice=476190476191 \
    --txpool.pricelimit=476190476191
```

The `config` mount is **required**. The image does not bake `config/` in,
because genesis and peer list differ per deployment; `docker-entrypoint.sh`
looks for `/windpay/config/genesis.json` and runs `geth init` with it the first
time the data volume is empty. Without the mount the container exits
immediately.

Bind the RPC port to `127.0.0.1` as shown. An HTTP RPC port on `0.0.0.0` is an
open, unauthenticated endpoint; put a reverse proxy with TLS in front if it must
be reachable.

### Without Docker

```bash
go run build/ci.go install -static ./cmd/geth

./build/bin/geth --datadir ./windpay-data init ./config/genesis.json

export WINDPAY_WNS_GUARD_CONTRACT=0xf7a1902B181239C8Cf973ed487c8d33D3Fb4B1C3
export WINDPAY_WNS_EMERGENCY=0x8e224b9634F6C1e6BE85eaf1904Be7840291e077
export WINDPAY_PERMISSIONING_CONTRACT=0xE331898d7658B248be8BdCA7c52FE70515aAEA20

./build/bin/geth \
  --datadir ./windpay-data \
  --config ./config/config.toml \
  --networkid 5552020 \
  --syncmode snap \
  --http --http.port 8545 --http.api eth,net,web3,parlia,txpool
```

**Use `--syncmode=snap`.** Blocks before 817,034 were made under Clique. Snap
sync checks every one of their headers and seals, then downloads the current
state from peers. `--syncmode=full` would re-run every Clique-era transaction
under Parlia rules, and that path is not supported.

Tested on 2026-12-16: an image built from this repository with
`docker build`, started from an empty data volume with `--syncmode=snap` and one
mainnet peer, synced to the head of mainnet in about 55 minutes. Its block hashes matched the production nodes, including the
fork block 817,034 and block 2,463,500.

`geth init` is only needed once. Re-running it on an initialised data directory
is harmless but does nothing.

### The gas-price floor

Mainnet rejects any transaction priced below **476,190,476,191 wei**
(~476.19 gwei) with `transaction gas price below minimum`. A 21,000-gas transfer
therefore costs exactly 0.01 WIND.

`config/config.toml` sets this in both places that matter —
`[Eth.TxPool] PriceLimit` and `[Eth.Miner] GasPrice`. Setting either **below**
the network floor is the dangerous direction: the node accepts transactions
every other node rejects, they sit in the pool forever, and a validator
configured that way produces blocks its peers refuse.

Verify any config change with `geth dumpconfig` before starting the node. An
unknown TOML key is not ignored — geth exits with "field X is not defined".

### Peering

Discovery is disabled (`NoDiscovery = true` in `config/config.toml`) because
there is nothing to discover: Windpay publishes no bootnodes and no DNS
discovery tree, and `params/bootnodes.go` is intentionally empty.

To join the network, obtain an enode address from the network operator and add
it to `config/config.toml`:

```toml
[Node.P2P]
StaticNodes = [
  "enode://<128-hex node id>@<host>:30303",
]
TrustedNodes = [
  "enode://<128-hex node id>@<host>:30303",
]
```

Windpay's P2P port is **30303**. Upstream BNB Smart Chain uses 30311, so an
enode copied from BSC documentation will not reach this network.

To get your own node's enode, for giving to a peer:

```bash
geth attach --exec "admin.nodeInfo.enode" /path/to/geth.ipc
```

### Checking it works

```bash
# Are we following the chain?
geth attach --exec "eth.blockNumber" /path/to/geth.ipc

# How many peers? Zero means the StaticNodes list is empty or unreachable.
geth attach --exec "admin.peers.length" /path/to/geth.ipc

# Compare against the public endpoint
curl -s -X POST https://rpc.windpay.org/rpc \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","method":"eth_blockNumber","params":[],"id":1}'
```

A healthy node sits within a block or two of the public endpoint and advances
every 3 seconds.

### Disk and memory

Measured on the production mainnet nodes at block ~881,900:

| Node type | Memory in use | Chain data |
|---|---|---|
| Sealer (validator) | ~215 MiB | ~438 MB |
| RPC, pruned | ~290 MiB | ~431 MB |
| Archive (`--gcmode=archive`) | ~262 MiB | ~965 MB |

All six production nodes run with a 1,200 MB container memory limit and sit well
under it. Use an SSD: the constraint is random-read IOPS on the state database,
and a node that falls behind the head on spinning disk does not catch up.

`--gcmode=archive` cannot be switched on later without re-syncing from genesis.
Decide before you start.

### If it will not sync

| Symptom | Cause |
|---|---|
| `BAD BLOCK` in the log, or the node stops at a fork block | It was initialised from an older `genesis.json` without the current forks. Delete the data directory and re-init from this repository's `config/genesis.json`. |
| `admin.peers.length` is 0 | `StaticNodes` empty or unreachable. This is the default state of a fresh clone. |
| Peers connect then drop | Genesis mismatch — the node was initialised from a different `genesis.json`, or from the testnet client. Delete the data directory and re-init. |
| `field X is not defined` at startup | An invalid key in `config.toml`. Check it with `geth dumpconfig`. |
| `transaction gas price below minimum` | Gas price below 476,190,476,191 wei. |
| Container exits immediately | The `config/` mount is missing, so `genesis.json` was not found. |

### Running a validator

Producing blocks additionally requires a registered validator with self-stake, a
consensus key and a BLS vote key. `cmd/blsproof` in this repository generates
the BLS proof-of-possession that registration requires.

Registering on mainnet costs **101,000 WIND** — 100,000 of self-stake plus a
1,000 WIND registration lock that is burned and never returned. The staking
rules are documented at https://explorer.windpay.org/docs/validators/overview.

Never run the same consensus key on two machines. Both will sign at the same
height, which is double-signing, and on mainnet it is slashed 200 WIND with
5 days of jail.

## Changes from upstream

See [WINDPAY-CHANGES.md](WINDPAY-CHANGES.md), which is also the modification
notice GPL-3.0 requires. In summary:

- `BreatheBlockInterval` is the production 1 day (`24 * 3600`). The separate
  testnet client shortens it to 10 minutes so validator-set updates can be
  observed quickly; that value must never be used here.
- `cmd/blsproof`, a helper that produces a validator's BLS proof-of-possession.
- The system contracts are replaced with Windpay-named builds at a fork block -
  see `core/systemcontracts/windpay_rename.go`.
- `core/systemcontracts/windpay_fork.go`, mainnet only: the system-contract
  bytecode installed at block 817,034, where this chain left Clique for Parlia.
  The testnet client has no equivalent - it was Parlia from genesis.
- **Fee burn lock**: 50 % of every fee burned, fixed in the ValidatorSet code (`core/systemcontracts/windpay_burnlock.go`).
- **Name requirement for senders** (`core/wnsguard`).
- **Account freezing as a consensus rule**, sender only (`core/permissioning`), and from block 2,463,500 read from the WindPayAccountFreeze contract (`core/permissioning/freezev2.go`).
- **ML-DSA post-quantum transactions** (type 5, `core/types/tx_pq.go`), the Key Registry system contract at `0x…5000` (`core/pqkeys`), and `cmd/pqtx`, a command-line tool that sends them.
- BNB Chain's historical hardfork upgrades were removed. Every one was keyed to
  BNB's own three networks, so on Windpay they could never apply.
- BSC and BNB names were renamed to Windpay and WIND throughout.

## Names that are deliberately still BSC or BNB

Four categories, none of which can change:

    eth/protocols/windpay/protocol.go
        const ProtocolName = "bsc"
        The string peers exchange to agree they speak the same protocol. A node
        built with a different value cannot peer with the running validators,
        which would halt the chain.

    consensus/parlia/abi.go
        The embedded ABI JSON of the system contracts. Parlia packs
        fourteen methods through it:

            addNodeIDs            getValidatorElectionInfo
            deposit               getValidators
            distributeFinalityReward   init
            getMiningValidators   initialize
            getNodeIDs            maxElectedValidators
            getTurnLength         removeNodeIDs
                                  slash
                                  updateValidatorSetV2

        Those fourteen must match the deployed contracts exactly or the call
        reverts. Everything else in the file is declarations parlia never
        packs.

    github.com/bnb-chain/... URLs
        Real upstream references, and attribution GPL-3.0 requires.

    core/genesis_alloc.go, go.sum, minified assets
        Encoded data and dependency hashes. Editing them corrupts the data or
        breaks the build.

Words that merely contain the letters bsc - Subscribe, BlobSchedule, dbscheme -
are not BSC references and are left alone.

## Licence

GPL-3.0 for the `cmd/` programs, LGPL-3.0 for the libraries, inherited from
go-ethereum via bnb-chain/bsc. See [COPYING](COPYING) and
[COPYING.LESSER](COPYING.LESSER).

Copyright notices in individual files belong to their original authors.
"# windpay-mainnet" 
