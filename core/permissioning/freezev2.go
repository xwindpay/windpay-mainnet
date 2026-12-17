package permissioning

import (
	"encoding/binary"
	"math"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Account freeze v2: the WindPayAccountFreeze contract (mainnet
// 0x2c59A3DE63F5FCef1D4BD395F56a6d548D704d1c). From WindpayFreezeV2Block the
// blocklist rule reads THIS contract instead of GethAccountPermissioning.
//
// Like v1, this reads storage directly: one trie lookup per field, no EVM call
// from inside transaction validation, and an answer that depends only on the
// state root and blockTime, so every node reaches the same verdict.
//
// It mirrors the contract's own isBlocked(address) exactly:
//
//	if (isUnblockable(addr)) return false;     // protected or whitelisted
//	uint64 until = _blocks[addr].until;
//	if (until == 0) return false;
//	if (until == PERMANENT) return true;        // type(uint64).max
//	return block.timestamp < until;
//
// with _isProtected(addr) = addr == 0 || addr == this || addr == owner ||
// addr == pendingOwner || isAdmin[addr].
//
// Storage layout, from `forge inspect WindPayAccountFreeze storageLayout` on the
// verified source, whose runtime code equals the deployed code except for the
// immutable WHITELIST_DELAY:
//
//	slot 0  owner                          (address, bytes 0..19)
//	slot 1  pendingOwner                   (address, bytes 0..19), paused (20), migrationOpen (21)
//	slot 2  mapping isAdmin                (address => bool)
//	slot 3  mapping isWhitelisted          (address => bool)
//	slot 5  mapping _blocks                (address => BlockInfo)
//
// BlockInfo's first slot packs until (uint64, the lowest 8 bytes) and blockedAt
// (the next 8); blockedBy does not fit and starts the next slot.
//
// Pause is deliberately ignored: in v2 pause only stops writes, and existing
// blocks stay in force (the contract's isBlocked does not read it). This is the
// opposite of v1, where pause lifted every block.
//
// There is no fail-closed case. An unset contract or missing state means "not
// blocked", the same fail-open stance as v1.
const (
	v2OwnerSlot        byte = 0
	v2PendingOwnerSlot byte = 1
	v2IsAdminSlot      byte = 2
	v2WhitelistSlot    byte = 3
	v2BlocksSlot       byte = 5
)

// v2Permanent is the contract's PERMANENT, type(uint64).max.
const v2Permanent = math.MaxUint64

func v2MappingKey(addr common.Address, slot byte) common.Hash {
	return crypto.Keccak256Hash(
		common.LeftPadBytes(addr.Bytes(), 32),
		common.LeftPadBytes([]byte{slot}, 32),
	)
}

// IsBlockedV2 reports whether addr is frozen in the v2 contract at contractAddr
// as of blockTime. blockTime MUST be the timestamp of the block being built or
// validated, never wall-clock time.
func IsBlockedV2(db StateReader, contractAddr common.Address, addr common.Address, blockTime uint64) bool {
	if db == nil || contractAddr == (common.Address{}) {
		return false
	}
	if addr == (common.Address{}) || addr == contractAddr {
		return false
	}
	if owner := common.BytesToAddress(db.GetState(contractAddr, common.Hash{31: v2OwnerSlot}).Bytes()[12:]); owner == addr {
		return false
	}
	if pending := common.BytesToAddress(db.GetState(contractAddr, common.Hash{31: v2PendingOwnerSlot}).Bytes()[12:]); pending == addr {
		return false
	}
	if db.GetState(contractAddr, v2MappingKey(addr, v2IsAdminSlot)) != (common.Hash{}) {
		return false
	}
	if db.GetState(contractAddr, v2MappingKey(addr, v2WhitelistSlot)) != (common.Hash{}) {
		return false
	}
	word := db.GetState(contractAddr, v2MappingKey(addr, v2BlocksSlot))
	until := binary.BigEndian.Uint64(word[24:32])
	switch {
	case until == 0:
		return false
	case until == v2Permanent:
		return true
	default:
		return blockTime < until
	}
}
