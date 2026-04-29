package cli

import (
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"

	"github.com/ayz6uem/gobot/internal/config"
	"github.com/ayz6uem/gobot/internal/erc20"
	"github.com/ayz6uem/gobot/internal/keymanager"
	"github.com/ayz6uem/gobot/internal/utils"
	"github.com/ayz6uem/gobot/internal/wallet"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/manifoldco/promptui"
	"github.com/spf13/viper"
)

type TradeInput struct {
	TradeType    string
	TokenIn      common.Address
	TokenOut     common.Address
	Amount       *big.Float
	Fee          uint64
	Slippage     float64
	Network      config.NetworkConfig
	PrivateKey   string
	RPCURL       string
	KeySource    wallet.KeySource
	KeyFile      string
	KeyPassword  string
}

func CollectTradeInput() (*TradeInput, error) {
	input := &TradeInput{}

	tradeTypePrompt := promptui.Select{
		Label: "选择交易类型",
		Items: []string{"买入", "卖出"},
	}

	_, tradeTypeResult, err := tradeTypePrompt.Run()
	if err != nil {
		return nil, fmt.Errorf("选择交易类型失败: %w", err)
	}

	if tradeTypeResult == "买入" {
		input.TradeType = "buy"
	} else {
		input.TradeType = "sell"
	}

	networkPrompt := promptui.Select{
		Label: "选择网络",
		Items: []string{"Arbitrum One", "Arbitrum Sepolia (测试网)"},
	}

	_, networkResult, err := networkPrompt.Run()
	if err != nil {
		return nil, fmt.Errorf("选择网络失败: %w", err)
	}

	if networkResult == "Arbitrum One" {
		input.Network = config.ArbitrumOne
	} else {
		input.Network = config.ArbitrumSepolia
	}

	rpcURL := viper.GetString("rpc")
	if rpcURL == "" {
		rpcPrompt := promptui.Prompt{
			Label:   "输入RPC端点 (留空使用默认)",
			Default: input.Network.RPCURL,
		}

		rpcResult, err := rpcPrompt.Run()
		if err != nil {
			return nil, fmt.Errorf("输入RPC失败: %w", err)
		}

		if rpcResult != "" {
			input.RPCURL = rpcResult
		} else {
			input.RPCURL = input.Network.RPCURL
		}
	} else {
		input.RPCURL = rpcURL
	}

	err = collectPrivateKeyInput(input)
	if err != nil {
		return nil, err
	}

	var tokenOptions []string
	var tokenMap map[string]common.Address

	if input.TradeType == "buy" {
		tokenOptions = []string{"WETH", "USDC", "DAI", "自定义代币"}
		tokenMap = map[string]common.Address{
			"WETH": input.Network.WETH,
			"USDC": input.Network.USDC,
			"DAI":  input.Network.DAI,
		}

		tokenPrompt := promptui.Select{
			Label: "选择要买入的代币",
			Items: tokenOptions,
		}

		_, tokenResult, err := tokenPrompt.Run()
		if err != nil {
			return nil, fmt.Errorf("选择代币失败: %w", err)
		}

		if tokenResult == "自定义代币" {
			customTokenResult, err := promptTokenAddress("买入代币")
			if err != nil {
				return nil, err
			}
			input.TokenOut = customTokenResult
		} else {
			input.TokenOut = tokenMap[tokenResult]
		}

		paymentTokenPrompt := promptui.Select{
			Label: "选择支付代币",
			Items: []string{"WETH", "USDC", "DAI"},
		}

		_, paymentTokenResult, err := paymentTokenPrompt.Run()
		if err != nil {
			return nil, fmt.Errorf("选择支付代币失败: %w", err)
		}

		input.TokenIn = tokenMap[paymentTokenResult]

	} else {
		tokenOptions = []string{"WETH", "USDC", "DAI", "自定义代币"}
		tokenMap = map[string]common.Address{
			"WETH": input.Network.WETH,
			"USDC": input.Network.USDC,
			"DAI":  input.Network.DAI,
		}

		tokenPrompt := promptui.Select{
			Label: "选择要卖出的代币",
			Items: tokenOptions,
		}

		_, tokenResult, err := tokenPrompt.Run()
		if err != nil {
			return nil, fmt.Errorf("选择代币失败: %w", err)
		}

		if tokenResult == "自定义代币" {
			customTokenResult, err := promptTokenAddress("卖出代币")
			if err != nil {
				return nil, err
			}
			input.TokenIn = customTokenResult
		} else {
			input.TokenIn = tokenMap[tokenResult]
		}

		receiveTokenPrompt := promptui.Select{
			Label: "选择接收代币",
			Items: []string{"WETH", "USDC", "DAI"},
		}

		_, receiveTokenResult, err := receiveTokenPrompt.Run()
		if err != nil {
			return nil, fmt.Errorf("选择接收代币失败: %w", err)
		}

		input.TokenOut = tokenMap[receiveTokenResult]
	}

	feePrompt := promptui.Select{
		Label: "选择交易费率",
		Items: []string{"0.05% (500)", "0.3% (3000)", "1% (10000)"},
	}

	_, feeResult, err := feePrompt.Run()
	if err != nil {
		return nil, fmt.Errorf("选择费率失败: %w", err)
	}

	switch feeResult {
	case "0.05% (500)":
		input.Fee = 500
	case "0.3% (3000)":
		input.Fee = 3000
	case "1% (10000)":
		input.Fee = 10000
	}

	var amountLabel string
	if input.TradeType == "buy" {
		amountLabel = "输入要买入的代币数量"
	} else {
		amountLabel = "输入要卖出的代币数量"
	}

	amountPrompt := promptui.Prompt{
		Label: amountLabel,
		Validate: func(input string) error {
			_, err := strconv.ParseFloat(input, 64)
			if err != nil {
				return fmt.Errorf("请输入有效的数字")
			}
			return nil
		},
	}

	amountResult, err := amountPrompt.Run()
	if err != nil {
		return nil, fmt.Errorf("输入数量失败: %w", err)
	}

	amountFloat, _ := strconv.ParseFloat(amountResult, 64)
	input.Amount = big.NewFloat(amountFloat)

	slippagePrompt := promptui.Select{
		Label: "选择滑点容忍度",
		Items: []string{"0.1%", "0.5%", "1%", "2%", "自定义"},
	}

	_, slippageResult, err := slippagePrompt.Run()
	if err != nil {
		return nil, fmt.Errorf("选择滑点失败: %w", err)
	}

	switch slippageResult {
	case "0.1%":
		input.Slippage = 0.1
	case "0.5%":
		input.Slippage = 0.5
	case "1%":
		input.Slippage = 1.0
	case "2%":
		input.Slippage = 2.0
	case "自定义":
		customSlippagePrompt := promptui.Prompt{
			Label: "输入自定义滑点 (%)",
			Validate: func(input string) error {
				_, err := strconv.ParseFloat(input, 64)
				if err != nil {
					return fmt.Errorf("请输入有效的数字")
				}
				return nil
			},
		}

		customSlippageResult, err := customSlippagePrompt.Run()
		if err != nil {
			return nil, fmt.Errorf("输入自定义滑点失败: %w", err)
		}

		customSlippage, _ := strconv.ParseFloat(customSlippageResult, 64)
		input.Slippage = customSlippage
	}

	fmt.Println("\n交易信息确认:")
	fmt.Println("------------------------")
	fmt.Printf("交易类型: %s\n", map[bool]string{true: "买入", false: "卖出"}[input.TradeType == "buy"])
	fmt.Printf("网络: %s\n", input.Network.Name)
	fmt.Printf("支付代币: %s (%s)\n", input.TokenIn.Hex(), utils.GetAddressType(input.TokenIn.Hex()))
	fmt.Printf("目标代币: %s (%s)\n", input.TokenOut.Hex(), utils.GetAddressType(input.TokenOut.Hex()))
	fmt.Printf("交易数量: %s\n", input.Amount.Text('f', -1))
	fmt.Printf("交易费率: %d\n", input.Fee)
	fmt.Printf("滑点容忍度: %.2f%%\n", input.Slippage)
	fmt.Println("------------------------")

	confirmPrompt := promptui.Select{
		Label: "确认以上信息并执行交易?",
		Items: []string{"是", "否"},
	}

	_, confirmResult, err := confirmPrompt.Run()
	if err != nil {
		return nil, fmt.Errorf("确认失败: %w", err)
	}

	if confirmResult == "否" {
		return nil, fmt.Errorf("用户取消交易")
	}

	return input, nil
}

func promptTokenAddress(tokenType string) (common.Address, error) {
	fmt.Printf("\n💡 提示: 你可以输入代币符号 (如 WETH, USDC) 或完整的合约地址\n")
	fmt.Printf("   支持的快捷输入: WETH, USDC, DAI\n")

	customTokenPrompt := promptui.Prompt{
		Label: fmt.Sprintf("输入%s合约地址或代币符号", tokenType),
		Validate: func(input string) error {
			if input == "" {
				return fmt.Errorf("地址不能为空")
			}

			suggestion := utils.SuggestAddress(input)
			if suggestion != "" {
				return nil
			}

			if !utils.IsValidAddress(input) {
				return fmt.Errorf("无效的地址格式，请输入有效的合约地址或代币符号 (如 WETH, USDC)")
			}

			return nil
		},
	}

	customTokenResult, err := customTokenPrompt.Run()
	if err != nil {
		return common.Address{}, fmt.Errorf("输入自定义代币地址失败: %w", err)
	}

	suggestion := utils.SuggestAddress(customTokenResult)
	if suggestion != "" {
		fmt.Printf("✓ 识别到代币符号 %s，自动转换为地址: %s\n", strings.ToUpper(customTokenResult), suggestion)
		return common.HexToAddress(suggestion), nil
	}

	validatedAddr, err := utils.ValidateAndFixAddress(customTokenResult)
	if err != nil {
		return common.Address{}, fmt.Errorf("地址验证失败: %w", err)
	}

	originalAddr := common.HexToAddress(customTokenResult)
	if originalAddr != validatedAddr {
		fmt.Printf("⚠️  地址已自动修正: %s -> %s\n", originalAddr.Hex(), validatedAddr.Hex())
	}

	addrType := utils.GetAddressType(validatedAddr.Hex())
	if addrType != "Unknown Token" {
		fmt.Printf("✓ 识别到代币: %s\n", addrType)
	}

	return validatedAddr, nil
}

func collectPrivateKeyInput(input *TradeInput) error {
	envKey := os.Getenv("GOBOT_PRIVATE_KEY")
	configKey := viper.GetString("private-key")

	if envKey != "" {
		fmt.Println("✓ 检测到环境变量 GOBOT_PRIVATE_KEY")
		input.PrivateKey = envKey
		input.KeySource = wallet.KeySourceEnv
		return nil
	}

	if configKey != "" {
		fmt.Println("⚠️  检测到配置文件中的私钥 (建议使用加密密钥文件)")
		input.PrivateKey = configKey
		input.KeySource = wallet.KeySourceConfig
		return nil
	}

	km, err := keymanager.NewKeyManager("")
	if err != nil {
		return fmt.Errorf("创建密钥管理器失败: %w", err)
	}

	keys, err := km.ListKeys()
	if err != nil {
		return fmt.Errorf("列出密钥失败: %w", err)
	}

	var keyOptions []string
	keyOptions = append(keyOptions, "从环境变量读取 (GOBOT_PRIVATE_KEY)")
	keyOptions = append(keyOptions, "手动输入私钥 (不推荐)")
	keyOptions = append(keyOptions, "导入新的私钥 (加密存储)")

	if len(keys) > 0 {
		for _, key := range keys {
			keyOptions = append(keyOptions, fmt.Sprintf("使用密钥文件: %s", key))
		}
	}

	keySourcePrompt := promptui.Select{
		Label: "选择私钥来源",
		Items: keyOptions,
	}

	_, keySourceResult, err := keySourcePrompt.Run()
	if err != nil {
		return fmt.Errorf("选择私钥来源失败: %w", err)
	}

	switch {
	case keySourceResult == "从环境变量读取 (GOBOT_PRIVATE_KEY)":
		if envKey == "" {
			return fmt.Errorf("环境变量 GOBOT_PRIVATE_KEY 未设置")
		}
		input.PrivateKey = envKey
		input.KeySource = wallet.KeySourceEnv
		return nil

	case keySourceResult == "手动输入私钥 (不推荐)":
		fmt.Println("\n⚠️  警告: 手动输入私钥不安全，建议使用加密密钥文件。")
		fmt.Println("   私钥可能会被记录在命令历史或终端日志中。")
		fmt.Println("   考虑使用 'gobot import-key' 命令导入私钥到加密密钥文件。\n")

		privateKeyPrompt := promptui.Prompt{
			Label: "输入钱包私钥",
			Mask:  '*',
			Validate: func(input string) error {
				if len(input) == 0 {
					return fmt.Errorf("私钥不能为空")
				}
				return nil
			},
		}

		privateKeyResult, err := privateKeyPrompt.Run()
		if err != nil {
			return fmt.Errorf("输入私钥失败: %w", err)
		}

		input.PrivateKey = privateKeyResult
		input.KeySource = wallet.KeySourceInteractive
		return nil

	case keySourceResult == "导入新的私钥 (加密存储)":
		return importNewKey(input, km)

	case strings.HasPrefix(keySourceResult, "使用密钥文件: "):
		keyFileName := strings.TrimPrefix(keySourceResult, "使用密钥文件: ")
		keyFilePath := km.GetKeyPath(keyFileName)

		passwordPrompt := promptui.Prompt{
			Label: "输入密钥文件密码",
			Mask:  '*',
			Validate: func(input string) error {
				if len(input) == 0 {
					return fmt.Errorf("密码不能为空")
				}
				return nil
			},
		}

		password, err := passwordPrompt.Run()
		if err != nil {
			return fmt.Errorf("输入密码失败: %w", err)
		}

		input.KeyFile = keyFilePath
		input.KeyPassword = password
		input.KeySource = wallet.KeySourceKeyFile
		return nil
	}

	return nil
}

func importNewKey(input *TradeInput, km *keymanager.KeyManager) error {
	fmt.Println("\n导入私钥到加密密钥文件:")
	fmt.Println("----------------------------------------")

	privateKeyPrompt := promptui.Prompt{
		Label: "输入要导入的私钥",
		Mask:  '*',
		Validate: func(input string) error {
			if len(input) == 0 {
				return fmt.Errorf("私钥不能为空")
			}
			return nil
		},
	}

	privateKey, err := privateKeyPrompt.Run()
	if err != nil {
		return fmt.Errorf("输入私钥失败: %w", err)
	}

	address, err := wallet.PrivateKeyToAddress(privateKey)
	if err != nil {
		return fmt.Errorf("无效的私钥: %w", err)
	}

	fmt.Printf("钱包地址: %s\n", address.Hex())

	passwordPrompt := promptui.Prompt{
		Label: "设置加密密码 (至少8个字符)",
		Mask:  '*',
		Validate: func(input string) error {
			if len(input) < 8 {
				return fmt.Errorf("密码至少需要8个字符")
			}
			return nil
		},
	}

	password, err := passwordPrompt.Run()
	if err != nil {
		return fmt.Errorf("输入密码失败: %w", err)
	}

	confirmPasswordPrompt := promptui.Prompt{
		Label: "确认密码",
		Mask:  '*',
		Validate: func(input string) error {
			if input != password {
				return fmt.Errorf("两次输入的密码不一致")
			}
			return nil
		},
	}

	_, err = confirmPasswordPrompt.Run()
	if err != nil {
		return fmt.Errorf("确认密码失败: %w", err)
	}

	keyFilePath, err := km.CreateEncryptedKey(privateKey, password, address.Hex())
	if err != nil {
		return fmt.Errorf("创建加密密钥文件失败: %w", err)
	}

	fmt.Printf("\n✓ 私钥已成功导入到加密密钥文件: %s\n", keyFilePath)
	fmt.Printf("✓ 密钥文件目录: %s\n", km.KeyDir())
	fmt.Println("   请记住你的密码，密码丢失将无法恢复私钥！\n")

	input.KeyFile = keyFilePath
	input.KeyPassword = password
	input.KeySource = wallet.KeySourceKeyFile
	return nil
}

func ConvertToWei(amount *big.Float, decimals uint8) *big.Int {
	decimalsInt := big.NewInt(int64(decimals))
	multiplier := new(big.Int).Exp(big.NewInt(10), decimalsInt, nil)
	multiplierFloat := new(big.Float).SetInt(multiplier)
	weiFloat := new(big.Float).Mul(amount, multiplierFloat)
	weiInt, _ := weiFloat.Int(nil)
	return weiInt
}

func ConvertFromWei(amount *big.Int, decimals uint8) *big.Float {
	decimalsInt := big.NewInt(int64(decimals))
	divisor := new(big.Int).Exp(big.NewInt(10), decimalsInt, nil)
	divisorFloat := new(big.Float).SetInt(divisor)
	amountFloat := new(big.Float).SetInt(amount)
	return new(big.Float).Quo(amountFloat, divisorFloat)
}

func GetTokenDecimals(client *ethclient.Client, tokenAddress common.Address) (uint8, error) {
	erc20Client := erc20.NewERC20Client(client)
	return erc20Client.Decimals(tokenAddress)
}

func SanitizePrivateKey(privateKey string) string {
	if len(privateKey) > 2 && strings.HasPrefix(privateKey, "0x") {
		return privateKey[2:]
	}
	return privateKey
}
