package permissioning_test

import (
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/permissioning"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/vm/runtime"
	"github.com/ethereum/go-ethereum/params"
	"github.com/holiman/uint256"
)

// Differential test: the REAL WindPayAccountFreeze bytecode (forge build of the
// verified source, testdata/WindPayAccountFreeze.json) runs in the node's own
// EVM, and IsBlockedV2's storage read must agree with the contract's own
// isBlocked(address) in every state the contract can be put in.

type artifact struct {
	ABI      json.RawMessage `json:"abi"`
	Bytecode struct {
		Object string `json:"object"`
	} `json:"bytecode"`
}

type harness struct {
	t     *testing.T
	abi   abi.ABI
	state *state.StateDB
	addr  common.Address
	time  uint64
	owner common.Address
}

func newHarness(t *testing.T) *harness {
	raw, err := os.ReadFile("testdata/WindPayAccountFreeze.json")
	if err != nil {
		t.Fatal(err)
	}
	var art artifact
	if err := json.Unmarshal(raw, &art); err != nil {
		t.Fatal(err)
	}
	parsed, err := abi.JSON(strings.NewReader(string(art.ABI)))
	if err != nil {
		t.Fatal(err)
	}
	sdb, _ := state.New(common.Hash{}, state.NewDatabaseForTesting())
	_ = rawdb.NewMemoryDatabase
	h := &harness{t: t, abi: parsed, state: sdb, time: 1_800_000_000, owner: common.HexToAddress("0xf4156E76902430BCBc1AA71D4B970f88b03eA348")}
	sdb.AddBalance(h.owner, uint256.NewInt(1e18), tracing.BalanceChangeUnspecified)

	ctorArgs, err := parsed.Pack("", uint64(3600), []common.Address{common.HexToAddress("0x00000000000000000000000000000000000000a1")})
	if err != nil {
		t.Fatal(err)
	}
	code := append(common.FromHex(art.Bytecode.Object), ctorArgs...)
	_, addr, _, err := runtime.Create(code, h.cfg(h.owner))
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	h.addr = addr
	return h
}

func (h *harness) cfg(from common.Address) *runtime.Config {
	return &runtime.Config{
		ChainConfig: params.TestChainConfig,
		Origin:      from,
		State:       h.state,
		Time:        h.time,
		BlockNumber: big.NewInt(1),
		GasLimit:    30_000_000,
		Difficulty:  big.NewInt(0),
	}
}

func (h *harness) send(from common.Address, method string, args ...interface{}) error {
	h.t.Helper()
	input, err := h.abi.Pack(method, args...)
	if err != nil {
		h.t.Fatalf("pack %s: %v", method, err)
	}
	_, _, err = runtime.Call(h.addr, input, h.cfg(from))
	return err
}

func (h *harness) must(from common.Address, method string, args ...interface{}) {
	h.t.Helper()
	if err := h.send(from, method, args...); err != nil {
		h.t.Fatalf("%s: %v", method, err)
	}
}

func (h *harness) contractSays(addr common.Address) bool {
	h.t.Helper()
	input, _ := h.abi.Pack("isBlocked", addr)
	ret, _, err := runtime.Call(h.addr, input, h.cfg(h.owner))
	if err != nil {
		h.t.Fatalf("isBlocked call: %v", err)
	}
	out, err := h.abi.Unpack("isBlocked", ret)
	if err != nil {
		h.t.Fatal(err)
	}
	return out[0].(bool)
}

// agree checks the node's answer against the contract's for addr, now.
func (h *harness) agree(name string, addr common.Address, want bool) {
	h.t.Helper()
	contract := h.contractSays(addr)
	node := permissioning.IsBlockedV2(h.state, h.addr, addr, h.time)
	if contract != want || node != want {
		h.t.Errorf("%s: want %v, contract says %v, node says %v", name, want, contract, node)
	}
}

func TestFreezeV2MatchesContract(t *testing.T) {
	h := newHarness(t)
	var (
		alice   = common.HexToAddress("0x00000000000000000000000000000000000a11ce")
		bob     = common.HexToAddress("0x0000000000000000000000000000000000000b0b")
		carol   = common.HexToAddress("0x00000000000000000000000000000000000ca201")
		admin   = common.HexToAddress("0x000000000000000000000000000000000000ad01")
		genesis = common.HexToAddress("0x00000000000000000000000000000000000000a1")
		next    = common.HexToAddress("0x000000000000000000000000000000000000beef")
	)

	h.agree("fresh address", alice, false)
	h.agree("owner", h.owner, false)
	h.agree("zero address", common.Address{}, false)
	h.agree("the contract itself", h.addr, false)
	h.agree("genesis-whitelisted", genesis, false)

	// Permanent block.
	h.must(h.owner, "blockAddress", alice, "scam")
	h.agree("permanently blocked", alice, true)
	h.agree("unrelated address", bob, false)

	// Temporary block: blocked until the expiry second, free from it on.
	h.must(h.owner, "blockAddressTemporary", bob, "temp", uint64(100))
	h.agree("temp block, start", bob, true)
	h.time += 99
	h.agree("temp block, 1s before expiry", bob, true)
	h.time += 1
	h.agree("temp block, at expiry", bob, false)
	h.time += 1000
	h.agree("temp block, long after", bob, false)

	// Admins are protected; blocking one reverts, and a block recorded before
	// the address became admin is masked while it is admin, then returns.
	h.must(h.owner, "blockAddress", carol, "before admin")
	h.agree("carol blocked", carol, true)
	h.must(h.owner, "addAdmin", carol)
	h.agree("carol now admin (block masked)", carol, false)
	h.must(h.owner, "removeAdmin", carol)
	h.agree("carol admin removed (old block returns)", carol, true)
	h.must(h.owner, "addAdmin", admin)
	if err := h.send(h.owner, "blockAddress", admin, "x"); err == nil {
		t.Fatal("blocking an admin must revert")
	}
	h.agree("admin", admin, false)

	// An admin blocks; pause leaves blocks in force (unlike v1).
	h.must(admin, "blockAddress", bob, "by admin")
	h.agree("blocked by admin", bob, true)
	h.must(h.owner, "pause")
	h.agree("paused: block stays", bob, true)
	h.agree("paused: other stays free", common.HexToAddress("0x1234"), false)
	h.must(h.owner, "unpause")

	// Pending owner is protected while pending.
	h.must(h.owner, "blockAddress", next, "pre")
	h.agree("next blocked", next, true)
	h.must(h.owner, "transferOwnership", next)
	h.agree("next is pendingOwner", next, false)

	// Whitelist: timelocked add, clears an existing block; removal is instant.
	h.must(h.owner, "proposeWhitelist", alice, "validator")
	h.agree("proposed, not yet whitelisted", alice, true)
	h.time += 3600
	h.must(h.owner, "executeWhitelist", alice, "validator")
	h.agree("whitelisted", alice, false)
	h.must(h.owner, "removeFromWhitelist", alice, "rotated")
	h.agree("removed from whitelist (block was cleared)", alice, false)
	if err := h.send(h.owner, "blockAddress", alice, "again"); err != nil {
		t.Fatalf("re-block: %v", err)
	}
	h.agree("blocked again", alice, true)

	// Unblock.
	h.must(h.owner, "unblockAddress", alice)
	h.agree("unblocked", alice, false)

	// Migration with an expiry and permanent.
	m1 := common.HexToAddress("0x00000000000000000000000000000000000000f1")
	m2 := common.HexToAddress("0x00000000000000000000000000000000000000f2")
	h.must(h.owner, "migrateBlocks", []common.Address{m1, m2}, []uint64{0, h.time + 50}, []string{"old", "old temp"})
	h.agree("migrated permanent", m1, true)
	h.agree("migrated temp", m2, true)
	h.time += 50
	h.agree("migrated temp expired", m2, false)

	// Ownership handover: old owner loses protection, new owner gains it.
	h.must(next, "acceptOwnership")
	h.agree("new owner", next, false)
	h.must(next, "blockAddress", h.owner, "old owner")
	h.agree("old owner now blockable", h.owner, true)
}

func TestFreezeV2FailsOpen(t *testing.T) {
	if permissioning.IsBlockedV2(nil, common.HexToAddress("0x2c59A3DE63F5FCef1D4BD395F56a6d548D704d1c"), common.HexToAddress("0x1"), 1) {
		t.Fatal("nil state must not block")
	}
	h := newHarness(t)
	if permissioning.IsBlockedV2(h.state, common.Address{}, common.HexToAddress("0x1"), 1) {
		t.Fatal("unset contract must not block")
	}
	// A contract address with no code and no storage blocks nobody.
	if permissioning.IsBlockedV2(h.state, common.HexToAddress("0x9999"), common.HexToAddress("0x1"), 1) {
		t.Fatal("empty contract must not block")
	}
}
