package uniswap

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"github.com/ayz6uem/gobot/internal/config"
	core "github.com/daoleno/uniswap-sdk-core/entities"
	"github.com/daoleno/uniswapv3-sdk/constants"
	"github.com/daoleno/uniswapv3-sdk/entities"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

type SwapParams struct {
	TokenIn      common.Address
	TokenOut     common.Address
	AmountIn     *big.Int
	Fee          uint64
	Slippage     float64
	Recipient    common.Address
	Deadline     *big.Int
}

type SwapResult struct {
	TransactionHash common.Hash
	AmountOut       *big.Int
	Price           *big.Float
}

type UniswapClient struct {
	client      *ethclient.Client
	network     config.NetworkConfig
	poolManager *PoolManager
}

func NewUniswapClient(client *ethclient.Client, network config.NetworkConfig) *UniswapClient {
	return &UniswapClient{
		client:      client,
		network:     network,
		poolManager: NewPoolManager(client, network),
	}
}

func (uc *UniswapClient) GetPool(tokenA, tokenB common.Address, fee uint64) (*entities.Pool, error) {
	return uc.poolManager.GetPool(tokenA, tokenB, fee)
}

func (uc *UniswapClient) GetQuoteExactInput(tokenIn, tokenOut common.Address, amountIn *big.Int, fee uint64) (*core.CurrencyAmount, error) {
	pool, err := uc.poolManager.GetPool(tokenIn, tokenOut, fee)
	if err != nil {
		return nil, fmt.Errorf("failed to get pool: %w", err)
	}

	tokenInCore := core.NewToken(uint(uc.network.ChainID.Uint64()), tokenIn, 18, "", "")
	inputAmount := core.FromRawAmount(tokenInCore, amountIn)

	outputAmount, _, err := pool.GetOutputAmount(inputAmount, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get output amount: %w", err)
	}

	return outputAmount, nil
}

func (uc *UniswapClient) GetQuoteExactOutput(tokenIn, tokenOut common.Address, amountOut *big.Int, fee uint64) (*core.CurrencyAmount, error) {
	pool, err := uc.poolManager.GetPool(tokenIn, tokenOut, fee)
	if err != nil {
		return nil, fmt.Errorf("failed to get pool: %w", err)
	}

	tokenOutCore := core.NewToken(uint(uc.network.ChainID.Uint64()), tokenOut, 18, "", "")
	outputAmount := core.FromRawAmount(tokenOutCore, amountOut)

	inputAmount, _, err := pool.GetInputAmount(outputAmount, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get input amount: %w", err)
	}

	return inputAmount, nil
}

func (uc *UniswapClient) Client() *ethclient.Client {
	return uc.client
}

func (uc *UniswapClient) Network() config.NetworkConfig {
	return uc.network
}

type PoolManager struct {
	client  *ethclient.Client
	network config.NetworkConfig
}

func NewPoolManager(client *ethclient.Client, network config.NetworkConfig) *PoolManager {
	return &PoolManager{
		client:  client,
		network: network,
	}
}

func (pm *PoolManager) GetPool(tokenA, tokenB common.Address, fee uint64) (*entities.Pool, error) {
	factoryABI, err := abi.JSON(strings.NewReader(`[{"inputs":[{"internalType":"address","name":"","type":"address"},{"internalType":"address","name":"","type":"address"},{"internalType":"uint24","name":"","type":"uint24"}],"name":"getPool","outputs":[{"internalType":"address","name":"","type":"address"}],"stateMutability":"view","type":"function"}]`))
	if err != nil {
		return nil, fmt.Errorf("failed to parse factory ABI: %w", err)
	}

	poolAddr, err := pm.callContract(pm.network.UniswapV3Factory, factoryABI, "getPool", tokenA, tokenB, fee)
	if err != nil {
		return nil, fmt.Errorf("failed to get pool address: %w", err)
	}

	poolAddress := common.HexToAddress(poolAddr[0].(common.Address).Hex())

	slot0, liquidity, err := pm.getPoolState(poolAddress)
	if err != nil {
		return nil, fmt.Errorf("failed to get pool state: %w", err)
	}

	tokenACore := core.NewToken(uint(pm.network.ChainID.Uint64()), tokenA, 18, "", "")
	tokenBCore := core.NewToken(uint(pm.network.ChainID.Uint64()), tokenB, 18, "", "")

	tickSpacing := constants.TickSpacings[constants.FeeAmount(fee)]

	ticks := []entities.Tick{
		{
			Index:          entities.NearestUsableTick(slot0.Tick, tickSpacing),
			LiquidityNet:   big.NewInt(0),
			LiquidityGross: big.NewInt(0),
		},
	}

	tickDataProvider, err := entities.NewTickListDataProvider(ticks, tickSpacing)
	if err != nil {
		return nil, fmt.Errorf("failed to create tick data provider: %w", err)
	}

	pool, err := entities.NewPool(
		tokenACore,
		tokenBCore,
		constants.FeeAmount(fee),
		slot0.SqrtPriceX96,
		liquidity,
		slot0.Tick,
		tickDataProvider,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create pool: %w", err)
	}

	return pool, nil
}

func (pm *PoolManager) getPoolState(poolAddress common.Address) (*Slot0, *big.Int, error) {
	poolABI, err := abi.JSON(strings.NewReader(`[{"inputs":[],"name":"slot0","outputs":[{"internalType":"uint160","name":"sqrtPriceX96","type":"uint160"},{"internalType":"int24","name":"tick","type":"int24"},{"internalType":"uint16","name":"observationIndex","type":"uint16"},{"internalType":"uint16","name":"observationCardinality","type":"uint16"},{"internalType":"uint16","name":"observationCardinalityNext","type":"uint16"},{"internalType":"uint8","name":"feeProtocol","type":"uint8"},{"internalType":"bool","name":"unlocked","type":"bool"}],"stateMutability":"view","type":"function"},{"inputs":[],"name":"liquidity","outputs":[{"internalType":"uint128","name":"","type":"uint128"}],"stateMutability":"view","type":"function"}]`))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse pool ABI: %w", err)
	}

	slot0Result, err := pm.callContract(poolAddress, poolABI, "slot0")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get slot0: %w", err)
	}

	liquidityResult, err := pm.callContract(poolAddress, poolABI, "liquidity")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get liquidity: %w", err)
	}

	slot0 := &Slot0{
		SqrtPriceX96: slot0Result[0].(*big.Int),
		Tick:         int(slot0Result[1].(int64)),
	}

	liquidity := liquidityResult[0].(*big.Int)

	return slot0, liquidity, nil
}

func (pm *PoolManager) callContract(address common.Address, contractABI abi.ABI, method string, params ...interface{}) ([]interface{}, error) {
	data, err := contractABI.Pack(method, params...)
	if err != nil {
		return nil, fmt.Errorf("failed to pack data: %w", err)
	}

	msg := ethereum.CallMsg{
		To:   &address,
		Data: data,
	}

	result, err := pm.client.CallContract(context.Background(), msg, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to call contract: %w", err)
	}

	return contractABI.Unpack(method, result)
}

type Slot0 struct {
	SqrtPriceX96 *big.Int
	Tick         int
}
