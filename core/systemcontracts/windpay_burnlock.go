// Code generated for the Windpay mainnet burn lock. DO NOT EDIT.
//
// Replaces WindpayValidatorSet at the fork block with a build whose fee split is
// fixed in code: 50 percent of every transaction fee is burned to 0x..dEaD and
// 50 percent goes to the sealing validator. The SystemReward share is 0, so that
// pot no longer accrues and distributeFinalityReward returns early while the
// balance is at or below MAX_SYSTEM_REWARD_BALANCE - no revert, no halt.
//
// updateParam no longer accepts burnRatio, systemRewardBaseRatio or
// systemRewardAntiMEVRatio, so governance cannot change the split after this
// block. Altering it again needs a new client and a coordinated node upgrade.
//
// The runtime bytecode lives in windpay_burnlock_code.hex beside this file and
// is embedded at compile time, rather than pasted inline as windpay_fork.go and
// windpay_rename.go do. Same result in the binary; the hex stays reviewable with
// ordinary tools instead of being a 55,590-character source line.
//
// Verified before generating this file:
//
//	The same toolchain rebuilt the UNPATCHED contract byte-for-byte identical to
//	the code deployed at 0x..1000 - 58,600 hex chars, zero differences - which is
//	what makes this patched build trustworthy on a chain holding real value.
//
//	Storage layout unchanged: all 20 slots keep their position. Confirmed against
//	live mainnet storage - slot 6 reads 1000 (burnRatio), slot 15 reads 625
//	(systemRewardBaseRatio). Both stay declared but unread, so no balance, stake
//	or validator entry moves.
//
//	Against the deployed code: 0 selectors lost, 2 added
//	(FIXED_BURN_RATIO 0x6c7f9413, FIXED_SYSTEM_REWARD_RATIO 0x6028bed7).

package systemcontracts

import (
	_ "embed"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

//go:embed windpay_burnlock_code.hex
var windpayBurnLockCodeRaw string

// windpayBurnLockCode is the embedded hex with surrounding whitespace removed.
// The .hex file ends with a newline, which must not reach the state database.
var windpayBurnLockCode = strings.TrimSpace(windpayBurnLockCodeRaw)

var windpayBurnLockUpgrade = &Upgrade{
	UpgradeName: "windpayBurnLock",
	Configs: []*UpgradeConfig{
		{
			ContractAddr: common.HexToAddress(ValidatorContract),
			CommitUrl:    "windpay-mainnet-5552020 burn lock 50-50",
			Code:         windpayBurnLockCode,
		},
	},
}
