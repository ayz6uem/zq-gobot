package cmd

import (
	"fmt"
	"math/big"

	"github.com/ayz6uem/gobot/internal/cli"
	"github.com/ayz6uem/gobot/internal/config"
	"github.com/ayz6uem/gobot/internal/wallet"
	"github.com/ethereum/go-ethereum/common"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var sellCmd = &cobra.Command{
	Use:   "sell",
	Short: "卖出代币",
	Long: `在Arbitrum网络上通过Uniswap V3卖出代币。

安全的私钥管理方式:
  1. 环境变量: export GOBOT_PRIVATE_KEY=你的私钥
  2. 加密密钥文件: 使用 'gobot import-key' 导入私钥
  3. 配置文件: ~/.gobot.yaml (不推荐)

⚠️  警告: 使用 --private-key 命令行参数不安全，私钥可能会被记录在命令历史中。

使用示例:
  # 交互式模式 (推荐)
  gobot sell

  # 命令行参数模式 (支持代币符号: WETH, USDC, DAI)
  gobot sell --token WETH --amount 0.1 --receive-token USDC --fee 3000 --slippage 0.5
  gobot sell --token 0x82aF49447D8a07e3bd95BD0d56f35241523fBab --amount 0.1 --receive-token USDC --fee 3000 --slippage 0.5

  # 使用加密密钥文件
  gobot sell --key-file ~/.gobot/keys/UTC--xxx --key-password 密码`,
	Run: func(cmd *cobra.Command, args []string) {
		token, _ := cmd.Flags().GetString("token")
		amount, _ := cmd.Flags().GetFloat64("amount")
		receiveToken, _ := cmd.Flags().GetString("receive-token")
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
			runInteractiveSell()
		} else {
			runNonInteractiveSell(token, amount, receiveToken, fee, slippage, privateKey, keyFile, keyPassword)
		}
	},
}

func init() {
	rootCmd.AddCommand(sellCmd)

	sellCmd.Flags().String("token", "", "要卖出的代币 (支持代币符号: WETH, USDC, DAI 或合约地址)")
	sellCmd.Flags().Float64("amount", 0, "卖出数量")
	sellCmd.Flags().String("receive-token", "WETH", "接收代币 (WETH, USDC, DAI 或合约地址)")
	sellCmd.Flags().Uint64("fee", 3000, "交易费率 (500, 3000, 10000)")
	sellCmd.Flags().Float64("slippage", 0.5, "滑点容忍度 (%)")

	sellCmd.Flags().String("private-key", "", "钱包私钥 (不安全，建议使用环境变量或密钥文件)")
	sellCmd.Flags().String("key-file", "", "加密密钥文件路径")
	sellCmd.Flags().String("key-password", "", "加密密钥文件密码")
}

func runInteractiveSell() {
	input, err := cli.CollectTradeInput()
	if err != nil {
		fmt.Printf("收集交易输入失败: %v\n", err)
		return
	}

	executeTrade(input)
}

func runNonInteractiveSell(token string, amount float64, receiveToken string, fee uint64, slippage float64, privateKey string, keyFile string, keyPassword string) {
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
			fmt.Println("  4. 使用交互式模式: gobot sell (不带参数)")
			return
		}
	}

	var tokenIn, tokenOut common.Address

	tokenIn, err = cli.ParseTokenAddress(token, network)
	if err != nil {
		fmt.Printf("解析卖出代币失败: %v\n", err)
		fmt.Println("支持的代币符号: WETH, USDC, DAI")
		fmt.Println("或使用完整的合约地址")
		return
	}

	tokenOut, err = cli.ParsePaymentToken(receiveToken, network)
	if err != nil {
		fmt.Printf("解析接收代币失败: %v\n", err)
		fmt.Println("支持的接收代币符号: WETH, USDC, DAI")
		fmt.Println("或使用完整的合约地址")
		return
	}

	input := &cli.TradeInput{
		TradeType:   "sell",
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
