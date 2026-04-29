package config

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

type NetworkConfig struct {
	Name           string
	ChainID        *big.Int
	RPCURL         string
	UniswapV3Router common.Address
	UniswapV3Factory common.Address
	WETH           common.Address
	USDC           common.Address
	DAI            common.Address
}

var (
	ArbitrumOne = NetworkConfig{
		Name:    "arbitrum",
		ChainID: big.NewInt(42161),
		RPCURL:  "https://arb1.arbitrum.io/rpc",
		UniswapV3Router:  common.HexToAddress("0xE592427A0AEce92De3Edee1F18E0157C0586156"),
		UniswapV3Factory: common.HexToAddress("0x1F98431c8aD98523631AE4a59f267346ea31F984"),
		WETH:   common.HexToAddress("0x82aF49447D8a07e3bd95BD0d56f35241523fBab"),
		USDC:   common.HexToAddress("0xaf88d065e77c8cC2239327C5EDb3A432268e583"),
		DAI:    common.HexToAddress("0xDA10009cBd5D07dd0CeCc66161FC93D7c9000da"),
	}

	ArbitrumSepolia = NetworkConfig{
		Name:    "arbitrum-sepolia",
		ChainID: big.NewInt(421614),
		RPCURL:  "https://sepolia-rollup.arbitrum.io/rpc",
		UniswapV3Router:  common.HexToAddress("0xE592427A0AEce92De3Edee1F18E0157C0586156"),
		UniswapV3Factory: common.HexToAddress("0x1F98431c8aD98523631AE4a59f267346ea31F984"),
		WETH:   common.HexToAddress("0x980B626742a0C35D71D69423281E48F5f0aF4e09"),
		USDC:   common.HexToAddress("0x75faf114eafb1BDbe2F0316DF893fd58CE46AA4d"),
		DAI:    common.HexToAddress("0x5870A16B47607d71a096602f37F5628d8F781Fd5"),
	}
)

var Networks = map[string]NetworkConfig{
	"arbitrum":         ArbitrumOne,
	"arbitrum-sepolia": ArbitrumSepolia,
}

func GetNetworkConfig(name string) NetworkConfig {
	if config, ok := Networks[name]; ok {
		return config
	}
	return ArbitrumOne
}
