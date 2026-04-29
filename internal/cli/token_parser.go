package cli

import (
	"fmt"
	"strings"

	"github.com/ayz6uem/gobot/internal/config"
	"github.com/ayz6uem/gobot/internal/utils"
	"github.com/ethereum/go-ethereum/common"
)

func ParseTokenAddress(input string, network config.NetworkConfig) (common.Address, error) {
	if input == "" {
		return common.Address{}, fmt.Errorf("token address cannot be empty")
	}

	upperInput := strings.ToUpper(strings.TrimSpace(input))

	switch upperInput {
	case "WETH":
		fmt.Printf("✓ 使用代币符号 WETH -> %s\n", network.WETH.Hex())
		return network.WETH, nil
	case "USDC":
		fmt.Printf("✓ 使用代币符号 USDC -> %s\n", network.USDC.Hex())
		return network.USDC, nil
	case "DAI":
		fmt.Printf("✓ 使用代币符号 DAI -> %s\n", network.DAI.Hex())
		return network.DAI, nil
	}

	suggestion := utils.SuggestAddress(input)
	if suggestion != "" {
		fmt.Printf("✓ 识别到代币符号 %s -> %s\n", strings.ToUpper(input), suggestion)
		return common.HexToAddress(suggestion), nil
	}

	validatedAddr, err := utils.ValidateAndFixAddress(input)
	if err != nil {
		return common.Address{}, fmt.Errorf("invalid token address '%s': %w", input, err)
	}

	originalAddr := common.HexToAddress(input)
	if originalAddr != validatedAddr {
		fmt.Printf("⚠️  地址已自动修正: %s -> %s\n", originalAddr.Hex(), validatedAddr.Hex())
	}

	addrType := utils.GetAddressType(validatedAddr.Hex())
	if addrType != "Unknown Token" {
		fmt.Printf("✓ 识别到代币: %s\n", addrType)
	} else {
		fmt.Printf("✓ 使用地址: %s\n", validatedAddr.Hex())
	}

	return validatedAddr, nil
}

func ParsePaymentToken(token string, network config.NetworkConfig) (common.Address, error) {
	switch strings.ToUpper(token) {
	case "WETH":
		return network.WETH, nil
	case "USDC":
		return network.USDC, nil
	case "DAI":
		return network.DAI, nil
	default:
		return ParseTokenAddress(token, network)
	}
}
