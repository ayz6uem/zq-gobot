package cmd

import (
	"fmt"

	"github.com/ayz6uem/gobot/internal/keymanager"
	"github.com/ayz6uem/gobot/internal/wallet"
	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
)

var importKeyCmd = &cobra.Command{
	Use:   "import-key",
	Short: "导入私钥到加密密钥文件",
	Long: `将私钥导入到加密密钥文件中，使用密码保护。

这是最安全的私钥管理方式。私钥将使用AES-128-GCM加密，
并使用PBKDF2密钥派生函数保护密码。

使用示例:
  # 交互式导入 (推荐)
  gobot import-key

  # 命令行参数导入
  gobot import-key --private-key 你的私钥 --password 你的密码`,
	Run: func(cmd *cobra.Command, args []string) {
		privateKey, _ := cmd.Flags().GetString("private-key")
		password, _ := cmd.Flags().GetString("password")

		if privateKey != "" && password != "" {
			runNonInteractiveImportKey(privateKey, password)
		} else {
			runInteractiveImportKey()
		}
	},
}

var listKeysCmd = &cobra.Command{
	Use:   "list-keys",
	Short: "列出所有已导入的密钥文件",
	Long: `列出所有存储在 ~/.gobot/keys/ 目录下的加密密钥文件。

使用示例:
  gobot list-keys`,
	Run: func(cmd *cobra.Command, args []string) {
		runListKeys()
	},
}

func init() {
	rootCmd.AddCommand(importKeyCmd)
	rootCmd.AddCommand(listKeysCmd)

	importKeyCmd.Flags().String("private-key", "", "要导入的私钥 (不推荐使用命令行参数)")
	importKeyCmd.Flags().String("password", "", "加密密码 (至少8个字符)")
}

func runInteractiveImportKey() {
	fmt.Println("\n导入私钥到加密密钥文件")
	fmt.Println("----------------------------------------")
	fmt.Println("⚠️  注意: 请确保在安全的环境下操作！")
	fmt.Println("   建议使用离线电脑或确保没有监控屏幕。\n")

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
		fmt.Printf("输入私钥失败: %v\n", err)
		return
	}

	address, err := wallet.PrivateKeyToAddress(privateKey)
	if err != nil {
		fmt.Printf("无效的私钥: %v\n", err)
		return
	}

	fmt.Printf("\n钱包地址: %s\n", address.Hex())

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
		fmt.Printf("输入密码失败: %v\n", err)
		return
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
		fmt.Printf("确认密码失败: %v\n", err)
		return
	}

	km, err := keymanager.NewKeyManager("")
	if err != nil {
		fmt.Printf("创建密钥管理器失败: %v\n", err)
		return
	}

	keyFilePath, err := km.CreateEncryptedKey(privateKey, password, address.Hex())
	if err != nil {
		fmt.Printf("创建加密密钥文件失败: %v\n", err)
		return
	}

	fmt.Println("\n✅ 私钥导入成功！")
	fmt.Println("----------------------------------------")
	fmt.Printf("密钥文件: %s\n", keyFilePath)
	fmt.Printf("密钥目录: %s\n", km.KeyDir())
	fmt.Println("\n⚠️  重要提示:")
	fmt.Println("   1. 请记住你的密码，密码丢失将无法恢复私钥！")
	fmt.Println("   2. 建议备份密钥文件到安全的离线存储位置。")
	fmt.Println("   3. 密钥文件权限已设置为 0600 (仅所有者可读)。\n")
}

func runNonInteractiveImportKey(privateKey string, password string) {
	fmt.Println("\n⚠️  警告: 使用命令行参数导入私钥不安全！")
	fmt.Println("   私钥和密码可能会被记录在命令历史中。")
	fmt.Println("   建议使用交互式模式: gobot import-key\n")

	if len(password) < 8 {
		fmt.Println("错误: 密码至少需要8个字符")
		return
	}

	address, err := wallet.PrivateKeyToAddress(privateKey)
	if err != nil {
		fmt.Printf("无效的私钥: %v\n", err)
		return
	}

	km, err := keymanager.NewKeyManager("")
	if err != nil {
		fmt.Printf("创建密钥管理器失败: %v\n", err)
		return
	}

	keyFilePath, err := km.CreateEncryptedKey(privateKey, password, address.Hex())
	if err != nil {
		fmt.Printf("创建加密密钥文件失败: %v\n", err)
		return
	}

	fmt.Println("\n✅ 私钥导入成功！")
	fmt.Println("----------------------------------------")
	fmt.Printf("钱包地址: %s\n", address.Hex())
	fmt.Printf("密钥文件: %s\n", keyFilePath)
}

func runListKeys() {
	km, err := keymanager.NewKeyManager("")
	if err != nil {
		fmt.Printf("创建密钥管理器失败: %v\n", err)
		return
	}

	keys, err := km.ListKeys()
	if err != nil {
		fmt.Printf("列出密钥失败: %v\n", err)
		return
	}

	fmt.Printf("\n密钥目录: %s\n", km.KeyDir())
	fmt.Println("----------------------------------------")

	if len(keys) == 0 {
		fmt.Println("未找到已导入的密钥文件。")
		fmt.Println("使用 'gobot import-key' 命令导入私钥。\n")
		return
	}

	fmt.Printf("找到 %d 个密钥文件:\n\n", len(keys))
	for i, key := range keys {
		fmt.Printf("%d. %s\n", i+1, key)
	}
	fmt.Println("")
}
