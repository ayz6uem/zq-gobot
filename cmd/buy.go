package cmd

import (
	"fmt"
	"math/big"

	"github.com/ayz6uem/gobot/internal/cli"
	"github.com/ayz6uem/gobot/internal/config"
	"github.com/ayz6uem/gobot/internal/swap"
	"github.com/ayz6uem/gobot/internal/uniswap"
	"github.com/ayz6uem/gobot/internal/wallet"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var buyCmd = &cobra.Command{
	Use:   "buy",
	Short: "买入代币",
	Long: `在Arbitrum网络上通过Uniswap V3买入代币。

安全的私钥管理方式:
  1. 环境变量: export GOBOT_PRIVATE_KEY=你的私钥
  2. 加密密钥文件: 使用 'gobot import-key' 导入私钥
  3. 配置文件: ~/.gobot.yaml (不推荐)

⚠️  警告: 使用 --private-key 命令行参数不安全，私钥可能会被记录在命令历史中。

使用示例:
  # 交互式模式 (推荐)
  gobot buy

  # 命令行参数模式 (支持代币符号: WETH, USDC, DAI)
  gobot buy --token WETH --amount 0.1 --payment-token USDC --fee 3000 --slippage 0.5
  gobot buy --token 0x82aF49447D8a07e3bd95BD0d56f35241523fBab --amount 0.1 --payment-token USDC --fee 3000 --slippage 0.5

  # 使用加密密钥文件
  gobot buy --key-file ~/.gobot/keys/UTC--xxx --key-password 密码`,
	Run: func(cmd *cobra.Command, args []string) {
		token, _ := cmd.Flags().GetString("token")
		amount, _ := cmd.Flags().GetFloat64("amount")
		paymentToken, _ := cmd.Flags().GetString("payment-token")
		fee, _ := cmd.Flags().GetUint64("fee")
		slippage, _ := cmd.Flags().GetFloat64("slippage")

		privateKey, _ := cmd.Flags().GetString("private-key")
		keyFile, _ := cmd.Flags().GetString("key-file")
		keyPassword, _ := cmd.Flags().GetString("key-password")

		if privateKey != "" {
			fmt.Println("\n⚠️  警告: 使用 --private-key 命令行参数不安全！")
			fmt.Println("   私钥可能会被记录在命令历史或终端日志中。")
			fmt.Println("   建议使用环境变量 GOBOT_PRIVATE_KEY 或加密密钥文件。\n")
		}

		if token == "" || amount == 0 {
			runInteractiveBuy()
		} else {
			runNonInteractiveBuy(token, amount, paymentToken, fee, slippage, privateKey, keyFile, keyPassword)
		}
	},
}

func init() {
	rootCmd.AddCommand(buyCmd)

	buyCmd.Flags().String("token", "", "要买入的代币 (支持代币符号: WETH, USDC, DAI 或合约地址)")
	buyCmd.Flags().Float64("amount", 0, "买入数量")
	buyCmd.Flags().String("payment-token", "WETH", "支付代币 (WETH, USDC, DAI 或合约地址)")
	buyCmd.Flags().Uint64("fee", 3000, "交易费率 (500, 3000, 10000)")
	buyCmd.Flags().Float64("slippage", 0.5, "滑点容忍度 (%)")

	buyCmd.Flags().String("private-key", "", "钱包私钥 (不安全，建议使用环境变量或密钥文件)")
	buyCmd.Flags().String("key-file", "", "加密密钥文件路径")
	buyCmd.Flags().String("key-password", "", "加密密钥文件密码")
}

func runInteractiveBuy() {
	input, err := cli.CollectTradeInput()
	if err != nil {
		fmt.Printf("收集交易输入失败: %v\n", err)
		return
	}

	executeTrade(input)
}

func runNonInteractiveBuy(token string, amount float64, paymentToken string, fee uint64, slippage float64, privateKey string, keyFile string, keyPassword string) {
	networkName := viper.GetString("network")
	network := config.GetNetworkConfig(networkName)

	rpcURL := viper.GetString("rpc")
	if rpcURL == "" {
		rpcURL = network.RPCURL
	}

	var w *wallet.Wallet
	var err error

	if keyFile != "" {
		if keyPassword == "" {
			fmt.Println("错误: 使用密钥文件时需要提供密码 (--key-password)")
			return
		}
		w, err = wallet.NewWalletFromKeyFile(keyFile, keyPassword)
		if err != nil {
			fmt.Printf("解密密钥文件失败: %v\n", err)
			return
		}
	} else if privateKey != "" {
		w, err = wallet.NewWalletFromPrivateKey(privateKey)
		if err != nil {
			fmt.Printf("创建钱包失败: %v\n", err)
			return
		}
	} else {
		w, err = wallet.NewWalletFromEnv()
		if err != nil {
			fmt.Println("错误: 未提供私钥。请使用以下方式之一:")
			fmt.Println("  1. 设置环境变量: export GOBOT_PRIVATE_KEY=你的私钥")
			fmt.Println("  2. 使用 --key-file 和 --key-password 参数")
			fmt.Println("  3. 使用 --private-key 参数 (不推荐)")
			fmt.Println("  4. 使用交互式模式: gobot buy (不带参数)")
			return
		}
	}

	var tokenIn, tokenOut common.Address

	tokenIn, err = cli.ParsePaymentToken(paymentToken, network)
	if err != nil {
		fmt.Printf("解析支付代币失败: %v\n", err)
		fmt.Println("支持的支付代币符号: WETH, USDC, DAI")
		fmt.Println("或使用完整的合约地址")
		return
	}

	tokenOut, err = cli.ParseTokenAddress(token, network)
	if err != nil {
		fmt.Printf("解析目标代币失败: %v\n", err)
		fmt.Println("支持的代币符号: WETH, USDC, DAI")
		fmt.Println("或使用完整的合约地址")
		return
	}

	input := &cli.TradeInput{
		TradeType:   "buy",
		TokenIn:     tokenIn,
		TokenOut:    tokenOut,
		Amount:      big.NewFloat(amount),
		Fee:         fee,
		Slippage:    slippage,
		Network:     network,
		PrivateKey:  privateKey,
		RPCURL:      rpcURL,
		KeySource:   w.KeySource(),
	}

	executeTradeWithWallet(input, w)
}

func executeTrade(input *cli.TradeInput) {
	fmt.Printf("\n连接到网络: %s...\n", input.Network.Name)

	client, err := ethclient.Dial(input.RPCURL)
	if err != nil {
		fmt.Printf("连接RPC失败: %v\n", err)
		return
	}
	defer client.Close()

	fmt.Println("初始化钱包...")

	var w *wallet.Wallet

	if input.KeySource == wallet.KeySourceKeyFile {
		w, err = wallet.NewWalletFromKeyFile(input.KeyFile, input.KeyPassword)
		if err != nil {
			fmt.Printf("解密密钥文件失败: %v\n", err)
			return
		}
	} else {
		w, err = wallet.NewWalletFromPrivateKey(input.PrivateKey)
		if err != nil {
			fmt.Printf("初始化钱包失败: %v\n", err)
			return
		}
	}

	executeTradeWithWalletAndClient(input, w, client)
}

func executeTradeWithWallet(input *cli.TradeInput, w *wallet.Wallet) {
	fmt.Printf("\n连接到网络: %s...\n", input.Network.Name)

	client, err := ethclient.Dial(input.RPCURL)
	if err != nil {
		fmt.Printf("连接RPC失败: %v\n", err)
		return
	}
	defer client.Close()

	executeTradeWithWalletAndClient(input, w, client)
}

func executeTradeWithWalletAndClient(input *cli.TradeInput, w *wallet.Wallet, client *ethclient.Client) {
	fmt.Printf("钱包地址: %s\n", w.Address().Hex())

	fmt.Println("获取代币小数位数...")

	var tokenInDecimals, tokenOutDecimals uint8
	var err error

	if input.TradeType == "buy" {
		tokenInDecimals, err = cli.GetTokenDecimals(client, input.TokenIn)
		if err != nil {
			fmt.Printf("获取支付代币小数位数失败: %v\n", err)
			return
		}
		tokenOutDecimals, err = cli.GetTokenDecimals(client, input.TokenOut)
		if err != nil {
			fmt.Printf("获取目标代币小数位数失败: %v\n", err)
			return
		}
	} else {
		tokenInDecimals, err = cli.GetTokenDecimals(client, input.TokenIn)
		if err != nil {
			fmt.Printf("获取卖出代币小数位数失败: %v\n", err)
			return
		}
		tokenOutDecimals, err = cli.GetTokenDecimals(client, input.TokenOut)
		if err != nil {
			fmt.Printf("获取接收代币小数位数失败: %v\n", err)
			return
		}
	}

	fmt.Printf("支付代币小数位数: %d\n", tokenInDecimals)
	fmt.Printf("目标代币小数位数: %d\n", tokenOutDecimals)

	executor := swap.NewSwapExecutor(client, input.Network, w)

	var result *uniswap.SwapResult

	if input.TradeType == "buy" {
		amountOutWei := cli.ConvertToWei(input.Amount, tokenOutDecimals)

		params := &uniswap.SwapParams{
			TokenIn:  input.TokenIn,
			TokenOut: input.TokenOut,
			AmountIn: big.NewInt(0),
			Fee:      input.Fee,
			Slippage: input.Slippage,
		}

		result, err = executor.ExecuteExactOutputSwap(params, amountOutWei)
	} else {
		amountInWei := cli.ConvertToWei(input.Amount, tokenInDecimals)

		params := &uniswap.SwapParams{
			TokenIn:  input.TokenIn,
			TokenOut: input.TokenOut,
			AmountIn: amountInWei,
			Fee:      input.Fee,
			Slippage: input.Slippage,
		}

		result, err = executor.ExecuteExactInputSwap(params)
	}

	if err != nil {
		fmt.Printf("交易执行失败: %v\n", err)
		return
	}

	fmt.Println("\n交易完成!")
	fmt.Println("------------------------")
	fmt.Printf("交易哈希: %s\n", result.TransactionHash.Hex())

	if input.TradeType == "buy" {
		amountOut := cli.ConvertFromWei(result.AmountOut, tokenOutDecimals)
		fmt.Printf("收到代币数量: %s\n", amountOut.Text('f', -1))
	} else {
		amountOut := cli.ConvertFromWei(result.AmountOut, tokenOutDecimals)
		fmt.Printf("收到代币数量: %s\n", amountOut.Text('f', -1))
	}

	fmt.Printf("实际价格: %s\n", result.Price.Text('f', 6))
	fmt.Println("------------------------")
}
