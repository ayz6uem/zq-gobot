package wallet

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"os"

	"github.com/ayz6uem/gobot/internal/keymanager"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type KeySource int

const (
	KeySourceNone KeySource = iota
	KeySourceEnv
	KeySourceConfig
	KeySourceKeyFile
	KeySourceInteractive
	KeySourceCommandLine
)

type Wallet struct {
	privateKey *ecdsa.PrivateKey
	address    common.Address
	keySource  KeySource
}

func NewWalletFromPrivateKey(privateKeyHex string) (*Wallet, error) {
	if privateKeyHex == "" {
		return nil, errors.New("private key is required")
	}

	if len(privateKeyHex) > 2 && privateKeyHex[:2] == "0x" {
		privateKeyHex = privateKeyHex[2:]
	}

	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return nil, fmt.Errorf("invalid private key: %w", err)
	}

	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("cannot assert type: publicKey is not of type *ecdsa.PublicKey")
	}

	address := crypto.PubkeyToAddress(*publicKeyECDSA)

	return &Wallet{
		privateKey: privateKey,
		address:    address,
		keySource:  KeySourceCommandLine,
	}, nil
}

func NewWalletFromEnv() (*Wallet, error) {
	privateKeyHex := os.Getenv("GOBOT_PRIVATE_KEY")
	if privateKeyHex == "" {
		return nil, errors.New("GOBOT_PRIVATE_KEY environment variable not set")
	}

	wallet, err := NewWalletFromPrivateKey(privateKeyHex)
	if err != nil {
		return nil, err
	}

	wallet.keySource = KeySourceEnv
	return wallet, nil
}

func NewWalletFromKeyFile(keyFilePath string, password string) (*Wallet, error) {
	km, err := keymanager.NewKeyManager("")
	if err != nil {
		return nil, fmt.Errorf("failed to create key manager: %w", err)
	}

	privateKeyHex, err := km.DecryptKey(keyFilePath, password)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt key file: %w", err)
	}

	wallet, err := NewWalletFromPrivateKey(privateKeyHex)
	if err != nil {
		return nil, err
	}

	wallet.keySource = KeySourceKeyFile
	return wallet, nil
}

func (w *Wallet) Address() common.Address {
	return w.address
}

func (w *Wallet) PrivateKey() *ecdsa.PrivateKey {
	return w.privateKey
}

func (w *Wallet) SignHash(hash []byte) ([]byte, error) {
	signature, err := crypto.Sign(hash, w.privateKey)
	if err != nil {
		return nil, err
	}
	return signature, nil
}

func (w *Wallet) KeySource() KeySource {
	return w.keySource
}

func PrivateKeyToAddress(privateKeyHex string) (common.Address, error) {
	if privateKeyHex == "" {
		return common.Address{}, errors.New("private key is required")
	}

	if len(privateKeyHex) > 2 && privateKeyHex[:2] == "0x" {
		privateKeyHex = privateKeyHex[2:]
	}

	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return common.Address{}, fmt.Errorf("invalid private key: %w", err)
	}

	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return common.Address{}, errors.New("cannot assert type: publicKey is not of type *ecdsa.PublicKey")
	}

	return crypto.PubkeyToAddress(*publicKeyECDSA), nil
}
