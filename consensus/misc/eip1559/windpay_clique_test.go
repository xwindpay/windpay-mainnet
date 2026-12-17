package eip1559

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

// Values read from Windpay mainnet (chain 5552020) headers.
func TestWindpayCliqueEraBaseFee(t *testing.T) {
	cfg := &params.ChainConfig{
		ChainID: big.NewInt(5552020), LondonBlock: big.NewInt(0),
		Clique: &params.CliqueConfig{Period: 5, Epoch: 30000},
		Parlia: &params.ParliaConfig{}, WindpayForkBlock: big.NewInt(817034),
	}
	hdr := func(n, fee, used uint64) *types.Header {
		return &types.Header{Number: new(big.Int).SetUint64(n), BaseFee: new(big.Int).SetUint64(fee), GasUsed: used, GasLimit: 30000000}
	}
	cases := []struct {
		parent *types.Header
		want   uint64
	}{
		{hdr(0, 4761904761905, 0), 4166666666667}, // block 1
		{hdr(1, 4166666666667, 0), 3645833333334}, // block 2
		{hdr(817032, 7, 0), 7},                    // block 817033, last Clique block
		{hdr(817033, 7, 0), 0},                    // block 817034, fork block
		{hdr(817034, 0, 2071222), 0},              // block 817035
		{hdr(2463500, 0, 0), 0},                   // current era
	}
	for _, c := range cases {
		if got := CalcBaseFee(cfg, c.parent); got.Uint64() != c.want {
			t.Errorf("child of %d: got %d want %d", c.parent.Number, got, c.want)
		}
	}
	// A chain that was Parlia from genesis (testnet) is unchanged: always 0.
	cfg.Clique, cfg.WindpayForkBlock = nil, nil
	if got := CalcBaseFee(cfg, hdr(0, 4761904761905, 0)); got.Sign() != 0 {
		t.Errorf("parlia-from-genesis: got %d want 0", got)
	}
}
