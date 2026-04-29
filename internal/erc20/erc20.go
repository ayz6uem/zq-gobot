package erc20

import (
	"context"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type ERC20Client struct {
	client *ethclient.Client
}

func NewERC20Client(client *ethclient.Client) *ERC20Client {
	return &ERC20Client{
		client: client,
	}
}

func (ec *ERC20Client) BalanceOf(tokenAddress common.Address, owner common.Address) (*big.Int, error) {
	erc20ABI, err := getERC20ABI()
	if err != nil {
		return nil, fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	result, err := ec.callContract(tokenAddress, erc20ABI, "balanceOf", owner)
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("contract returned empty result for balanceOf")
	}

	balance, ok := result[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("unexpected result type for balanceOf: %T", result[0])
	}

	return balance, nil
}

func (ec *ERC20Client) Allowance(tokenAddress common.Address, owner common.Address, spender common.Address) (*big.Int, error) {
	erc20ABI, err := getERC20ABI()
	if err != nil {
		return nil, fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	result, err := ec.callContract(tokenAddress, erc20ABI, "allowance", owner, spender)
	if err != nil {
		return nil, fmt.Errorf("failed to get allowance: %w", err)
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("contract returned empty result for allowance")
	}

	allowance, ok := result[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("unexpected result type for allowance: %T", result[0])
	}

	return allowance, nil
}

func (ec *ERC20Client) Decimals(tokenAddress common.Address) (uint8, error) {
	erc20ABI, err := getERC20ABI()
	if err != nil {
		return 0, fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	if (tokenAddress == common.Address{}) {
		return 0, fmt.Errorf("token address is empty")
	}

	code, err := ec.client.CodeAt(context.Background(), tokenAddress, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to check if contract exists: %w", err)
	}
	if len(code) == 0 {
		return 0, fmt.Errorf("no contract found at address %s - please verify the token address is correct", tokenAddress.Hex())
	}

	result, err := ec.callContract(tokenAddress, erc20ABI, "decimals")
	if err != nil {
		return 0, fmt.Errorf("failed to get decimals from contract %s: %w", tokenAddress.Hex(), err)
	}

	if len(result) == 0 {
		return 0, fmt.Errorf("contract %s returned empty result for decimals() - this may not be a valid ERC20 token", tokenAddress.Hex())
	}

	decimals, ok := result[0].(uint8)
	if !ok {
		bigDecimals, ok := result[0].(*big.Int)
		if ok {
			if bigDecimals.IsUint64() {
				return uint8(bigDecimals.Uint64()), nil
			}
		}
		return 0, fmt.Errorf("unexpected result type for decimals: %T (value: %v)", result[0], result[0])
	}

	return decimals, nil
}

func (ec *ERC20Client) Approve(tokenAddress common.Address, spender common.Address, amount *big.Int, opts *bind.TransactOpts) (*types.Transaction, error) {
	erc20ABI, err := getERC20ABI()
	if err != nil {
		return nil, fmt.Errorf("failed to parse ERC20 ABI: %w", err)
	}

	data, err := erc20ABI.Pack("approve", spender, amount)
	if err != nil {
		return nil, fmt.Errorf("failed to pack data: %w", err)
	}

	nonce, err := ec.client.PendingNonceAt(context.Background(), opts.From)
	if err != nil {
		return nil, fmt.Errorf("failed to get nonce: %w", err)
	}

	gasPrice, err := ec.client.SuggestGasPrice(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get gas price: %w", err)
	}

	tx := types.NewTransaction(
		nonce,
		tokenAddress,
		big.NewInt(0),
		uint64(100000),
		gasPrice,
		data,
	)

	signedTx, err := opts.Signer(opts.From, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to sign transaction: %w", err)
	}

	err = ec.client.SendTransaction(context.Background(), signedTx)
	if err != nil {
		return nil, fmt.Errorf("failed to send transaction: %w", err)
	}

	return signedTx, nil
}

func (ec *ERC20Client) callContract(address common.Address, contractABI abi.ABI, method string, params ...interface{}) ([]interface{}, error) {
	data, err := contractABI.Pack(method, params...)
	if err != nil {
		return nil, fmt.Errorf("failed to pack data for method %s: %w", method, err)
	}

	msg := ethereum.CallMsg{
		To:   &address,
		Data: data,
	}

	result, err := ec.client.CallContract(context.Background(), msg, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to call contract method %s: %w", method, err)
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("contract returned empty response for method %s", method)
	}

	unpackedResult, err := contractABI.Unpack(method, result)
	if err != nil {
		return nil, fmt.Errorf("failed to unpack result for method %s: %w (result length: %d bytes)", method, err, len(result))
	}

	return unpackedResult, nil
}

func getERC20ABI() (abi.ABI, error) {
	erc20ABIJSON := `[{"inputs":[{"internalType":"address","name":"account","type":"address"}],"name":"balanceOf","outputs":[{"internalType":"uint256","name":"","type":"uint256"}],"stateMutability":"view","type":"function"},{"inputs":[{"internalType":"address","name":"owner","type":"address"},{"internalType":"address","name":"spender","type":"address"}],"name":"allowance","outputs":[{"internalType":"uint256","name":"","type":"uint256"}],"stateMutability":"view","type":"function"},{"inputs":[{"internalType":"address","name":"spender","type":"address"},{"internalType":"uint256","name":"amount","type":"uint256"}],"name":"approve","outputs":[{"internalType":"bool","name":"","type":"bool"}],"stateMutability":"nonpayable","type":"function"},{"inputs":[],"name":"decimals","outputs":[{"internalType":"uint8","name":"","type":"uint8"}],"stateMutability":"view","type":"function"},{"inputs":[],"name":"name","outputs":[{"internalType":"string","name":"","type":"string"}],"stateMutability":"view","type":"function"},{"inputs":[],"name":"symbol","outputs":[{"internalType":"string","name":"","type":"string"}],"stateMutability":"view","type":"function"},{"inputs":[],"name":"totalSupply","outputs":[{"internalType":"uint256","name":"","type":"uint256"}],"stateMutability":"view","type":"function"}]`

	return abi.JSON(strings.NewReader(erc20ABIJSON))
}
