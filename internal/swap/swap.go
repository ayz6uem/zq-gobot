package swap

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ayz6uem/gobot/internal/config"
	"github.com/ayz6uem/gobot/internal/erc20"
	"github.com/ayz6uem/gobot/internal/uniswap"
	"github.com/ayz6uem/gobot/internal/wallet"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type SwapExecutor struct {
	client        *ethclient.Client
	network       config.NetworkConfig
	wallet        *wallet.Wallet
	uniswapClient *uniswap.UniswapClient
	erc20Client   *erc20.ERC20Client
}

func NewSwapExecutor(client *ethclient.Client, network config.NetworkConfig, w *wallet.Wallet) *SwapExecutor {
	return &SwapExecutor{
		client:        client,
		network:       network,
		wallet:        w,
		uniswapClient: uniswap.NewUniswapClient(client, network),
		erc20Client:   erc20.NewERC20Client(client),
	}
}

func (se *SwapExecutor) ExecuteExactInputSwap(params *uniswap.SwapParams) (*uniswap.SwapResult, error) {
	fmt.Println("开始执行精确输入交易...")

	if params.Deadline == nil {
		params.Deadline = big.NewInt(time.Now().Add(30 * time.Minute).Unix())
	}

	if params.Recipient == (common.Address{}) {
		params.Recipient = se.wallet.Address()
	}

	quoteAmount, err := se.uniswapClient.GetQuoteExactInput(
		params.TokenIn,
		params.TokenOut,
		params.AmountIn,
		params.Fee,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get quote: %w", err)
	}

	expectedOutput := quoteAmount.Quotient()
	slippageMultiplier := big.NewFloat(1 - params.Slippage/100)
	amountOutMin := new(big.Float).Mul(new(big.Float).SetInt(expectedOutput), slippageMultiplier)
	amountOutMinInt, _ := amountOutMin.Int(nil)

	fmt.Printf("预期输出: %s\n", quoteAmount.ToSignificant(6))
	fmt.Printf("最小输出 (滑点 %f%%): %s\n", params.Slippage, amountOutMinInt.String())

	if params.TokenIn != se.network.WETH {
		allowance, err := se.erc20Client.Allowance(
			params.TokenIn,
			se.wallet.Address(),
			se.network.UniswapV3Router,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to check allowance: %w", err)
		}

		if allowance.Cmp(params.AmountIn) < 0 {
			fmt.Println("授权额度不足，正在批准...")

			auth, err := se.getTransactor()
			if err != nil {
				return nil, fmt.Errorf("failed to get transactor: %w", err)
			}

			maxUint256 := new(big.Int).Exp(big.NewInt(2), big.NewInt(256), nil)
			maxUint256.Sub(maxUint256, big.NewInt(1))

			tx, err := se.erc20Client.Approve(
				params.TokenIn,
				se.network.UniswapV3Router,
				maxUint256,
				auth,
			)
			if err != nil {
				return nil, fmt.Errorf("failed to approve: %w", err)
			}

			fmt.Printf("授权交易已发送: %s\n", tx.Hash().Hex())
			fmt.Println("等待授权交易确认...")

			receipt, err := se.waitForTransaction(tx.Hash())
			if err != nil {
				return nil, fmt.Errorf("failed to wait for approval: %w", err)
			}

			if receipt.Status != 1 {
				return nil, fmt.Errorf("approval transaction failed")
			}

			fmt.Println("授权交易已确认")
		}
	}

	fmt.Println("正在发送交易...")

	swapParams := &ExactInputSingleParams{
		TokenIn:           params.TokenIn,
		TokenOut:          params.TokenOut,
		Fee:               params.Fee,
		Recipient:         params.Recipient,
		Deadline:          params.Deadline,
		AmountIn:          params.AmountIn,
		AmountOutMinimum:  amountOutMinInt,
		SqrtPriceLimitX96: big.NewInt(0),
	}

	tx, err := se.swapExactInputSingle(swapParams)
	if err != nil {
		return nil, fmt.Errorf("failed to swap: %w", err)
	}

	fmt.Printf("交易已发送: %s\n", tx.Hash().Hex())
	fmt.Println("等待交易确认...")

	receipt, err := se.waitForTransaction(tx.Hash())
	if err != nil {
		return nil, fmt.Errorf("failed to wait for transaction: %w", err)
	}

	if receipt.Status != 1 {
		return nil, fmt.Errorf("transaction failed")
	}

	fmt.Println("交易已确认!")

	amountOut, err := se.getAmountOutFromReceipt(receipt, params.TokenOut)
	if err != nil {
		fmt.Printf("警告: 无法从收据中提取输出金额: %v\n", err)
		amountOut = expectedOutput
	}

	price := se.calculatePrice(params.AmountIn, amountOut)

	return &uniswap.SwapResult{
		TransactionHash: tx.Hash(),
		AmountOut:       amountOut,
		Price:           price,
	}, nil
}

func (se *SwapExecutor) ExecuteExactOutputSwap(params *uniswap.SwapParams, amountOut *big.Int) (*uniswap.SwapResult, error) {
	fmt.Println("开始执行精确输出交易...")

	if params.Deadline == nil {
		params.Deadline = big.NewInt(time.Now().Add(30 * time.Minute).Unix())
	}

	if params.Recipient == (common.Address{}) {
		params.Recipient = se.wallet.Address()
	}

	quoteAmount, err := se.uniswapClient.GetQuoteExactOutput(
		params.TokenIn,
		params.TokenOut,
		amountOut,
		params.Fee,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get quote: %w", err)
	}

	expectedInput := quoteAmount.Quotient()
	slippageMultiplier := big.NewFloat(1 + params.Slippage/100)
	amountInMaximum := new(big.Float).Mul(new(big.Float).SetInt(expectedInput), slippageMultiplier)
	amountInMaximumInt, _ := amountInMaximum.Int(nil)

	fmt.Printf("预期输入: %s\n", quoteAmount.ToSignificant(6))
	fmt.Printf("最大输入 (滑点 %f%%): %s\n", params.Slippage, amountInMaximumInt.String())

	if params.TokenIn != se.network.WETH {
		allowance, err := se.erc20Client.Allowance(
			params.TokenIn,
			se.wallet.Address(),
			se.network.UniswapV3Router,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to check allowance: %w", err)
		}

		if allowance.Cmp(amountInMaximumInt) < 0 {
			fmt.Println("授权额度不足，正在批准...")

			auth, err := se.getTransactor()
			if err != nil {
				return nil, fmt.Errorf("failed to get transactor: %w", err)
			}

			maxUint256 := new(big.Int).Exp(big.NewInt(2), big.NewInt(256), nil)
			maxUint256.Sub(maxUint256, big.NewInt(1))

			tx, err := se.erc20Client.Approve(
				params.TokenIn,
				se.network.UniswapV3Router,
				maxUint256,
				auth,
			)
			if err != nil {
				return nil, fmt.Errorf("failed to approve: %w", err)
			}

			fmt.Printf("授权交易已发送: %s\n", tx.Hash().Hex())
			fmt.Println("等待授权交易确认...")

			receipt, err := se.waitForTransaction(tx.Hash())
			if err != nil {
				return nil, fmt.Errorf("failed to wait for approval: %w", err)
			}

			if receipt.Status != 1 {
				return nil, fmt.Errorf("approval transaction failed")
			}

			fmt.Println("授权交易已确认")
		}
	}

	fmt.Println("正在发送交易...")

	swapParams := &ExactOutputSingleParams{
		TokenIn:           params.TokenIn,
		TokenOut:          params.TokenOut,
		Fee:               params.Fee,
		Recipient:         params.Recipient,
		Deadline:          params.Deadline,
		AmountOut:         amountOut,
		AmountInMaximum:   amountInMaximumInt,
		SqrtPriceLimitX96: big.NewInt(0),
	}

	tx, err := se.swapExactOutputSingle(swapParams)
	if err != nil {
		return nil, fmt.Errorf("failed to swap: %w", err)
	}

	fmt.Printf("交易已发送: %s\n", tx.Hash().Hex())
	fmt.Println("等待交易确认...")

	receipt, err := se.waitForTransaction(tx.Hash())
	if err != nil {
		return nil, fmt.Errorf("failed to wait for transaction: %w", err)
	}

	if receipt.Status != 1 {
		return nil, fmt.Errorf("transaction failed")
	}

	fmt.Println("交易已确认!")

	amountIn, err := se.getAmountInFromReceipt(receipt, params.TokenIn)
	if err != nil {
		fmt.Printf("警告: 无法从收据中提取输入金额: %v\n", err)
		amountIn = expectedInput
	}

	price := se.calculatePrice(amountIn, amountOut)

	return &uniswap.SwapResult{
		TransactionHash: tx.Hash(),
		AmountOut:       amountOut,
		Price:           price,
	}, nil
}

func (se *SwapExecutor) getTransactor() (*bind.TransactOpts, error) {
	chainID := se.network.ChainID

	auth, err := bind.NewKeyedTransactorWithChainID(
		se.wallet.PrivateKey(),
		chainID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create transactor: %w", err)
	}

	gasPrice, err := se.client.SuggestGasPrice(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get gas price: %w", err)
	}

	auth.GasPrice = gasPrice
	auth.GasLimit = uint64(500000)

	return auth, nil
}

func (se *SwapExecutor) waitForTransaction(txHash common.Hash) (*types.Receipt, error) {
	for {
		receipt, err := se.client.TransactionReceipt(context.Background(), txHash)
		if err == nil {
			return receipt, nil
		}

		if err.Error() != "not found" {
			return nil, err
		}

		time.Sleep(2 * time.Second)
	}
}

func (se *SwapExecutor) swapExactInputSingle(params *ExactInputSingleParams) (*types.Transaction, error) {
	routerABI, err := abi.JSON(strings.NewReader(`[{"inputs":[{"components":[{"internalType":"address","name":"tokenIn","type":"address"},{"internalType":"address","name":"tokenOut","type":"address"},{"internalType":"uint24","name":"fee","type":"uint24"},{"internalType":"address","name":"recipient","type":"address"},{"internalType":"uint256","name":"deadline","type":"uint256"},{"internalType":"uint256","name":"amountIn","type":"uint256"},{"internalType":"uint256","name":"amountOutMinimum","type":"uint256"},{"internalType":"uint160","name":"sqrtPriceLimitX96","type":"uint160"}],"internalType":"struct ISwapRouter.ExactInputSingleParams","name":"params","type":"tuple"}],"name":"exactInputSingle","outputs":[{"internalType":"uint256","name":"amountOut","type":"uint256"}],"stateMutability":"payable","type":"function"}]`))
	if err != nil {
		return nil, fmt.Errorf("failed to parse router ABI: %w", err)
	}

	data, err := routerABI.Pack("exactInputSingle", *params)
	if err != nil {
		return nil, fmt.Errorf("failed to pack data: %w", err)
	}

	auth, err := se.getTransactor()
	if err != nil {
		return nil, fmt.Errorf("failed to get transactor: %w", err)
	}

	nonce, err := se.client.PendingNonceAt(context.Background(), auth.From)
	if err != nil {
		return nil, fmt.Errorf("failed to get nonce: %w", err)
	}

	var value *big.Int
	if params.TokenIn == se.network.WETH {
		value = params.AmountIn
	} else {
		value = big.NewInt(0)
	}

	tx := types.NewTransaction(
		nonce,
		se.network.UniswapV3Router,
		value,
		auth.GasLimit,
		auth.GasPrice,
		data,
	)

	signedTx, err := auth.Signer(auth.From, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to sign transaction: %w", err)
	}

	err = se.client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return nil, fmt.Errorf("failed to send transaction: %w", err)
	}

	return signedTx, nil
}

func (se *SwapExecutor) swapExactOutputSingle(params *ExactOutputSingleParams) (*types.Transaction, error) {
	routerABI, err := abi.JSON(strings.NewReader(`[{"inputs":[{"components":[{"internalType":"address","name":"tokenIn","type":"address"},{"internalType":"address","name":"tokenOut","type":"address"},{"internalType":"uint24","name":"fee","type":"uint24"},{"internalType":"address","name":"recipient","type":"address"},{"internalType":"uint256","name":"deadline","type":"uint256"},{"internalType":"uint256","name":"amountOut","type":"uint256"},{"internalType":"uint256","name":"amountInMaximum","type":"uint256"},{"internalType":"uint160","name":"sqrtPriceLimitX96","type":"uint160"}],"internalType":"struct ISwapRouter.ExactOutputSingleParams","name":"params","type":"tuple"}],"name":"exactOutputSingle","outputs":[{"internalType":"uint256","name":"amountIn","type":"uint256"}],"stateMutability":"payable","type":"function"}]`))
	if err != nil {
		return nil, fmt.Errorf("failed to parse router ABI: %w", err)
	}

	data, err := routerABI.Pack("exactOutputSingle", *params)
	if err != nil {
		return nil, fmt.Errorf("failed to pack data: %w", err)
	}

	auth, err := se.getTransactor()
	if err != nil {
		return nil, fmt.Errorf("failed to get transactor: %w", err)
	}

	nonce, err := se.client.PendingNonceAt(context.Background(), auth.From)
	if err != nil {
		return nil, fmt.Errorf("failed to get nonce: %w", err)
	}

	var value *big.Int
	if params.TokenIn == se.network.WETH {
		value = params.AmountInMaximum
	} else {
		value = big.NewInt(0)
	}

	tx := types.NewTransaction(
		nonce,
		se.network.UniswapV3Router,
		value,
		auth.GasLimit,
		auth.GasPrice,
		data,
	)

	signedTx, err := auth.Signer(auth.From, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to sign transaction: %w", err)
	}

	err = se.client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return nil, fmt.Errorf("failed to send transaction: %w", err)
	}

	return signedTx, nil
}

func (se *SwapExecutor) getAmountOutFromReceipt(receipt *types.Receipt, tokenOut common.Address) (*big.Int, error) {
	for _, log := range receipt.Logs {
		if log.Address == tokenOut && len(log.Topics) >= 3 {
			if log.Topics[0].Hex() == "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef" {
				return new(big.Int).SetBytes(log.Data), nil
			}
		}
	}
	return nil, fmt.Errorf("transfer event not found")
}

func (se *SwapExecutor) getAmountInFromReceipt(receipt *types.Receipt, tokenIn common.Address) (*big.Int, error) {
	for _, log := range receipt.Logs {
		if log.Address == tokenIn && len(log.Topics) >= 3 {
			if log.Topics[0].Hex() == "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef" {
				return new(big.Int).SetBytes(log.Data), nil
			}
		}
	}
	return nil, fmt.Errorf("transfer event not found")
}

func (se *SwapExecutor) calculatePrice(amountIn, amountOut *big.Int) *big.Float {
	inFloat := new(big.Float).SetInt(amountIn)
	outFloat := new(big.Float).SetInt(amountOut)

	price := new(big.Float).Quo(inFloat, outFloat)
	return price
}

type ExactInputSingleParams struct {
	TokenIn           common.Address
	TokenOut          common.Address
	Fee               uint64
	Recipient         common.Address
	Deadline          *big.Int
	AmountIn          *big.Int
	AmountOutMinimum  *big.Int
	SqrtPriceLimitX96 *big.Int
}

type ExactOutputSingleParams struct {
	TokenIn           common.Address
	TokenOut          common.Address
	Fee               uint64
	Recipient         common.Address
	Deadline          *big.Int
	AmountOut         *big.Int
	AmountInMaximum   *big.Int
	SqrtPriceLimitX96 *big.Int
}
