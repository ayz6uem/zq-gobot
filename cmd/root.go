package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "gobot",
	Short: "Uniswap交易工具 - 在Arbitrum网络上买卖代币",
	Long: `Gobot是一个基于Uniswap V3的去中心化交易CLI工具，
支持在Arbitrum网络上进行代币买卖交易。

主要功能：
- 买入代币
- 卖出代币
- 多步交互式交易流程
- 实时价格计算
- 交易结果展示`,
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.gobot.yaml)")
	rootCmd.PersistentFlags().String("network", "arbitrum", "网络名称 (arbitrum, arbitrum-sepolia)")
	rootCmd.PersistentFlags().String("rpc", "", "自定义RPC端点")
	rootCmd.PersistentFlags().String("private-key", "", "钱包私钥")

	viper.BindPFlag("network", rootCmd.PersistentFlags().Lookup("network"))
	viper.BindPFlag("rpc", rootCmd.PersistentFlags().Lookup("rpc"))
	viper.BindPFlag("private-key", rootCmd.PersistentFlags().Lookup("private-key"))
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		viper.AddConfigPath(home)
		viper.SetConfigType("yaml")
		viper.SetConfigName(".gobot")
	}

	viper.AutomaticEnv()
	viper.SetEnvPrefix("GOBOT")

	if err := viper.ReadInConfig(); err == nil {
		fmt.Fprintln(os.Stderr, "Using config file:", viper.ConfigFileUsed())
	}
}
