package utils

import (
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

func ValidateAndFixAddress(input string) (common.Address, error) {
	if input == "" {
		return common.Address{}, fmt.Errorf("address is empty")
	}

	cleanInput := strings.TrimSpace(input)

	if !strings.HasPrefix(cleanInput, "0x") && !strings.HasPrefix(cleanInput, "0X") {
		cleanInput = "0x" + cleanInput
	}

	cleanInput = strings.ToLower(cleanInput)
	cleanInput = "0x" + strings.TrimLeft(cleanInput[2:], "0")

	if len(cleanInput) < 42 {
		padding := 42 - len(cleanInput)
		cleanInput = "0x" + strings.Repeat("0", padding) + cleanInput[2:]
	}

	if !common.IsHexAddress(cleanInput) {
		return common.Address{}, fmt.Errorf("invalid address format: %s", input)
	}

	return common.HexToAddress(cleanInput), nil
}

func IsValidAddress(input string) bool {
	if input == "" {
		return false
	}

	cleanInput := strings.TrimSpace(input)

	if !strings.HasPrefix(cleanInput, "0x") && !strings.HasPrefix(cleanInput, "0X") {
		cleanInput = "0x" + cleanInput
	}

	return common.IsHexAddress(cleanInput)
}

func FormatAddress(input string) string {
	addr, err := ValidateAndFixAddress(input)
	if err != nil {
		return input
	}
	return addr.Hex()
}

func ChecksumAddress(input string) (string, error) {
	addr, err := ValidateAndFixAddress(input)
	if err != nil {
		return "", err
	}
	return strings.ToLower(addr.Hex()), nil
}

func GetAddressType(input string) string {
	addr, err := ValidateAndFixAddress(input)
	if err != nil {
		return "Invalid"
	}

	address := strings.ToLower(addr.Hex())

	switch address {
	case "0x82af49447d8a07e3bd95bd0d56f35241523fbab":
		return "WETH (Arbitrum One)"
	case "0xaf88d065e77c8cc2239327c5edb3a432268e583":
		return "USDC (Arbitrum One)"
	case "0xfd086bc7cd5c481dcc9c85ebe47817c68a6774":
		return "USDT (Arbitrum One)"
	case "0xda10009cbd5d07dd0cecc66161fc93d7c9000da":
		return "DAI (Arbitrum One)"
	default:
		return "Unknown Token"
	}
}

func SuggestAddress(input string) string {
	lowerInput := strings.ToLower(strings.TrimSpace(input))
	lowerInput = strings.TrimPrefix(lowerInput, "0x")
	lowerInput = strings.TrimLeft(lowerInput, "0")

	knownAddresses := map[string]string{
		"weth": "0x82af49447d8a07e3bd95bd0d56f35241523fbab",
		"usdc": "0xaf88d065e77c8cc2239327c5edb3a432268e583",
		"usdt": "0xfd086bc7cd5c481dcc9c85ebe47817c68a6774",
		"dai":  "0xda10009cbd5d07dd0cecc66161fc93d7c9000da",
	}

	if suggestion, exists := knownAddresses[lowerInput]; exists {
		return suggestion
	}

	return ""
}
