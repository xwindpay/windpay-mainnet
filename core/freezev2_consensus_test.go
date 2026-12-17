package core

import (
	"encoding/binary"
	"errors"
	"math"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/permissioning"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
)

// The switch from the v1 blocklist (GethAccountPermissioning, node env) to the
// v2 contract (WindPayAccountFreeze, chain config) at WindpayFreezeV2Block.
// core/permissioning's differential test proves the v2 storage decoding against
// the real bytecode; this proves the consensus rule picks the right contract
// on each side of the fork.

var v2Contract = common.HexToAddress("0x2c59A3DE63F5FCef1D4BD395F56a6d548D704d1c")

func v2Slot(addr common.Address, slot byte) common.Hash {
	return crypto.Keccak256Hash(common.LeftPadBytes(addr.Bytes(), 32), common.LeftPadBytes([]byte{slot}, 32))
}

func v2Config(blocklist, v2Block *big.Int, withAddr bool) *params.ChainConfig {
	cfg := *params.TestChainConfig
	cfg.WindpayBlocklistBlock = blocklist
	cfg.WindpayFreezeV2Block = v2Block
	if withAddr {
		a := v2Contract
		cfg.WindpayFreezeV2Contract = &a
	}
	return &cfg
}

// twoListState: v1 blocks onlyV1, v2 blocks onlyV2 (permanently) and has `admin` as an admin
// who is ALSO blocked in v1.
func twoListState(t *testing.T, onlyV1, onlyV2, admin common.Address) *state.StateDB {
	t.Helper()
	sdb, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	if err != nil {
		t.Fatal(err)
	}
	// v1
	sdb.SetState(blContract, common.Hash{31: blOwnerSlot}, common.BytesToHash(blOwner.Bytes()))
	sdb.SetState(blContract, blRecordSlot(onlyV1), blPackRecord(true, 100, 0))
	sdb.SetState(blContract, blRecordSlot(admin), blPackRecord(true, 100, 0))
	// v2
	sdb.SetState(v2Contract, common.Hash{31: 0}, common.BytesToHash(blOwner.Bytes()))
	var w common.Hash
	binary.BigEndian.PutUint64(w[24:32], math.MaxUint64)
	sdb.SetState(v2Contract, v2Slot(onlyV2, 5), w)
	sdb.SetState(v2Contract, v2Slot(admin, 2), common.Hash{31: 1})
	return sdb
}

var (
	v1Only  = common.HexToAddress("0x00000000000000000000000000000000000000c1")
	v2Only  = common.HexToAddress("0x00000000000000000000000000000000000000c2")
	v2Admin = common.HexToAddress("0x00000000000000000000000000000000000000c3")
)

func TestFreezeV2SwitchAtForkBlock(t *testing.T) {
	permissioning.SetContract(blContract)
	defer permissioning.SetContract(common.Address{})
	cfg := v2Config(big.NewInt(10), big.NewInt(100), true)
	sdb := twoListState(t, v1Only, v2Only, v2Admin)

	// Block 99: v1 rules.
	if err := runPreCheck(cfg, sdb, 99, 1_000_000, v1Only, &blVictim); !errors.Is(err, ErrAccountBlocked) {
		t.Fatalf("99: v1-blocked sender must be rejected, err = %v", err)
	}
	if err := runPreCheck(cfg, sdb, 99, 1_000_000, v2Only, &blVictim); err != nil {
		t.Fatalf("99: v2 must not apply before its fork, err = %v", err)
	}
	// Block 100 (the fork block itself) and later: v2 rules, v1 ignored.
	for _, n := range []uint64{100, 101, 5_000_000} {
		if err := runPreCheck(cfg, sdb, n, 1_000_000, v2Only, &blVictim); !errors.Is(err, ErrAccountBlocked) {
			t.Fatalf("%d: v2-blocked sender must be rejected, err = %v", n, err)
		}
		if err := runPreCheck(cfg, sdb, n, 1_000_000, v1Only, &blVictim); err != nil {
			t.Fatalf("%d: v1 must be ignored after the v2 fork, err = %v", n, err)
		}
		if err := runPreCheck(cfg, sdb, n, 1_000_000, v2Admin, &blVictim); err != nil {
			t.Fatalf("%d: a v2 admin is protected even if v1 blocked it, err = %v", n, err)
		}
	}
}

func TestFreezeV2SenderOnly(t *testing.T) {
	cfg := v2Config(big.NewInt(10), big.NewInt(100), true)
	sdb := twoListState(t, v1Only, v2Only, v2Admin)
	if err := runPreCheck(cfg, sdb, 100, 1_000_000, blSender, &v2Only); err != nil {
		t.Fatalf("paying a v2-blocked address must stay valid, err = %v", err)
	}
}

func TestFreezeV2NeedsAddress(t *testing.T) {
	permissioning.SetContract(blContract)
	defer permissioning.SetContract(common.Address{})
	// Fork block set but no address: v2 never activates, v1 stays in force.
	cfg := v2Config(big.NewInt(10), big.NewInt(100), false)
	sdb := twoListState(t, v1Only, v2Only, v2Admin)
	if err := runPreCheck(cfg, sdb, 200, 1_000_000, v1Only, &blVictim); !errors.Is(err, ErrAccountBlocked) {
		t.Fatalf("without an address v1 must stay in force, err = %v", err)
	}
	if err := runPreCheck(cfg, sdb, 200, 1_000_000, v2Only, &blVictim); err != nil {
		t.Fatalf("without an address v2 must not apply, err = %v", err)
	}
}

func TestFreezeV2UnscheduledIsInert(t *testing.T) {
	permissioning.SetContract(blContract)
	defer permissioning.SetContract(common.Address{})
	cfg := v2Config(big.NewInt(10), nil, true)
	sdb := twoListState(t, v1Only, v2Only, v2Admin)
	if err := runPreCheck(cfg, sdb, 5_000_000, 1_000_000, v2Only, &blVictim); err != nil {
		t.Fatalf("unscheduled v2 must not apply, err = %v", err)
	}
}
