package keymanager

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

const (
	KeyFileVersion = 1
	SaltSize       = 32
	NonceSize      = 12
	Iterations     = 100000
)

type EncryptedKeyFile struct {
	Version    int    `json:"version"`
	Crypto     Crypto `json:"crypto"`
	Address    string `json:"address"`
	CreateTime int64  `json:"create_time"`
}

type Crypto struct {
	Cipher       string `json:"cipher"`
	CipherText   string `json:"ciphertext"`
	CipherParams CipherParams `json:"cipherparams"`
	KDF          string `json:"kdf"`
	KDFParams    KDFParams `json:"kdfparams"`
	MAC          string `json:"mac"`
}

type CipherParams struct {
	IV string `json:"iv"`
}

type KDFParams struct {
	DKLen      int    `json:"dklen"`
	Salt       string `json:"salt"`
	C          int    `json:"c"`
	PRF        string `json:"prf"`
}

type KeyManager struct {
	keyDir string
}

func NewKeyManager(keyDir string) (*KeyManager, error) {
	if keyDir == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		keyDir = filepath.Join(homeDir, ".gobot", "keys")
	}

	if err := os.MkdirAll(keyDir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create key directory: %w", err)
	}

	return &KeyManager{keyDir: keyDir}, nil
}

func (km *KeyManager) CreateEncryptedKey(privateKeyHex string, password string, address string) (string, error) {
	privateKeyHex = strings.TrimPrefix(privateKeyHex, "0x")

	salt := make([]byte, SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	nonce := make([]byte, NonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	key := pbkdf2.Key([]byte(password), salt, Iterations, 32, sha256.New)

	privateKeyBytes := []byte(privateKeyHex)

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create AES cipher: %w", err)
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	ciphertext := aesGCM.Seal(nil, nonce, privateKeyBytes, nil)

	macData := append(key[16:], ciphertext...)
	mac := sha256.Sum256(macData)

	keyFile := &EncryptedKeyFile{
		Version: KeyFileVersion,
		Crypto: Crypto{
			Cipher:     "aes-128-gcm",
			CipherText: fmt.Sprintf("%x", ciphertext),
			CipherParams: CipherParams{
				IV: fmt.Sprintf("%x", nonce),
			},
			KDF: "pbkdf2",
			KDFParams: KDFParams{
				DKLen: 32,
				Salt:  fmt.Sprintf("%x", salt),
				C:     Iterations,
				PRF:   "hmac-sha256",
			},
			MAC: fmt.Sprintf("%x", mac),
		},
		Address:    address,
		CreateTime: 0,
	}

	keyFileJSON, err := json.MarshalIndent(keyFile, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal key file: %w", err)
	}

	filename := fmt.Sprintf("UTC--%s--%s", "now", strings.ToLower(address))
	filepath := filepath.Join(km.keyDir, filename)

	if err := os.WriteFile(filepath, keyFileJSON, 0600); err != nil {
		return "", fmt.Errorf("failed to write key file: %w", err)
	}

	return filepath, nil
}

func (km *KeyManager) DecryptKey(keyFilePath string, password string) (string, error) {
	keyFileData, err := os.ReadFile(keyFilePath)
	if err != nil {
		return "", fmt.Errorf("failed to read key file: %w", err)
	}

	var keyFile EncryptedKeyFile
	if err := json.Unmarshal(keyFileData, &keyFile); err != nil {
		return "", fmt.Errorf("failed to unmarshal key file: %w", err)
	}

	salt, err := hexDecode(keyFile.Crypto.KDFParams.Salt)
	if err != nil {
		return "", fmt.Errorf("failed to decode salt: %w", err)
	}

	nonce, err := hexDecode(keyFile.Crypto.CipherParams.IV)
	if err != nil {
		return "", fmt.Errorf("failed to decode nonce: %w", err)
	}

	ciphertext, err := hexDecode(keyFile.Crypto.CipherText)
	if err != nil {
		return "", fmt.Errorf("failed to decode ciphertext: %w", err)
	}

	key := pbkdf2.Key([]byte(password), salt, keyFile.Crypto.KDFParams.C, keyFile.Crypto.KDFParams.DKLen, sha256.New)

	macData := append(key[16:], ciphertext...)
	expectedMAC := sha256.Sum256(macData)
	actualMAC, err := hexDecode(keyFile.Crypto.MAC)
	if err != nil {
		return "", fmt.Errorf("failed to decode MAC: %w", err)
	}

	if string(expectedMAC[:]) != string(actualMAC) {
		return "", errors.New("invalid password or corrupted key file")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create AES cipher: %w", err)
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}

	return string(plaintext), nil
}

func (km *KeyManager) ListKeys() ([]string, error) {
	files, err := os.ReadDir(km.keyDir)
	if err != nil {
		return nil, fmt.Errorf("failed to list key files: %w", err)
	}

	var keys []string
	for _, file := range files {
		if !file.IsDir() && strings.HasPrefix(file.Name(), "UTC--") {
			keys = append(keys, file.Name())
		}
	}

	return keys, nil
}

func (km *KeyManager) GetKeyPath(filename string) string {
	return filepath.Join(km.keyDir, filename)
}

func (km *KeyManager) KeyDir() string {
	return km.keyDir
}

func hexDecode(s string) ([]byte, error) {
	var result []byte
	for i := 0; i < len(s); i += 2 {
		if i+1 >= len(s) {
			return nil, fmt.Errorf("invalid hex string length")
		}
		var b byte
		_, err := fmt.Sscanf(s[i:i+2], "%02x", &b)
		if err != nil {
			return nil, err
		}
		result = append(result, b)
	}
	return result, nil
}
