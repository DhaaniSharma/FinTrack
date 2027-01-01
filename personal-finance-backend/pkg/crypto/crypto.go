package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"golang.org/x/crypto/hkdf"
)

var masterKey []byte

// LoadMasterKey loads and validates the MASTER_ENCRYPTION_KEY from env
func LoadMasterKey() error {
	keyStr := os.Getenv("MASTER_ENCRYPTION_KEY")
	if keyStr == "" {
		return errors.New("MASTER_ENCRYPTION_KEY env variable is required but not set")
	}
	// We hash the env key so any length string resolves to a cryptographically strong 32-byte key
	hash := sha256.Sum256([]byte(keyStr))
	masterKey = hash[:]
	return nil
}

// DeriveKey derives a unique 32-byte user-specific encryption key using HKDF
func DeriveKeyEncryptionKey(userID int) ([]byte, error) {
	if len(masterKey) == 0 { // If the masterKey is not generated then generating the masterKey
		if err := LoadMasterKey(); err != nil {
			return nil, err
		}
	}

	// Use user-specific ID to derive a distinct key for each user
	salt := []byte("zenora-user-salt-" + strconv.Itoa(userID))
	info := []byte("zenora-user-key-derivation") // This is a bug : Incase, an info is changed, as no other info is stored, it becomes impossible for the backend to decrypt the old data. Fix : Create a Map that stores, the info along with the versions.

	hkdfReader := hkdf.New(sha256.New, masterKey, salt, info)

	userKeyEncryptionKey := make([]byte, 32) // 32 bytes for AES-256
	if _, err := io.ReadFull(hkdfReader, userKeyEncryptionKey); err != nil {
		return nil, fmt.Errorf("failed to derive user key encryption key: %w", err)
	}

	return userKeyEncryptionKey, nil
}

// Generate the random Data Encryption Key :
func GenerateRandomDataEncryptionKey() ([]byte, error) {
	userDataEncryptionKey := make([]byte, 32)
	_, err := rand.Read(userDataEncryptionKey)
	if err != nil {
		return nil, err
	}
	return userDataEncryptionKey, nil
}

// Encrypt the DEK using the KEK

func EncryptUserDataEncryptionKey(userKeyEncryptionKey []byte, userDataEncryptionKey []byte) ([]byte, error) {
	if len(userDataEncryptionKey) == 0 {
		return nil, errors.New("DEK cannot be empty")
	}

	if len(userKeyEncryptionKey) == 0 {
		return nil, errors.New("KEK cannont be empty")
	}

	block, err := aes.NewCipher(userKeyEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("Failed to create cipher block : %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("Failed to create GCM : %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("Failed to generate nonce : %w", err)
	}

	encryptedUserDataEncryptionKey := gcm.Seal(nonce, nonce, userDataEncryptionKey, nil)

	return encryptedUserDataEncryptionKey, nil

}

func DecryptUserDataEncryptionKey(userKeyEncryptionKey []byte, encryptedUserDataEncryptionKey []byte) ([]byte, error) {
	if len(userKeyEncryptionKey) == 0 {
		return nil, errors.New("KEK is not found")
	}

	if len(encryptedUserDataEncryptionKey) == 0 {
		return nil, errors.New("Encrypted DEK is not found")
	}

	block, err := aes.NewCipher(userKeyEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("Failed to create cipher block : %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("Failed to create GCM : %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(encryptedUserDataEncryptionKey) < nonceSize {
		return nil, errors.New("Encrypted DEK is shorter than the nonce size")
	}

	nonce, ciphertext := encryptedUserDataEncryptionKey[:nonceSize], encryptedUserDataEncryptionKey[nonceSize:]

	userDataEncryptionKey, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("Failed to decrypt or authenticate DEK : %w", err)
	}

	return userDataEncryptionKey, nil

}

// Encrypt encrypts a plaintext string using AES-256-GCM and the DEK
func Encrypt(userDataEncryptionKey []byte, plaintext string) (string, error) {
	// There is no problem with empty text, cause, if the user intentionally enters one we need to allow that.
	if len(userDataEncryptionKey) != 32 || len(userDataEncryptionKey) == 0 {
		return "", errors.New("No proper DEK found")
	}

	block, err := aes.NewCipher(userDataEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("Failed to create block : %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("Failed to create GCM : %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("Failed to create nonce : %w", err)
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts an AES-256-GCM encrypted base64 string using the DEK
func Decrypt(cryptoText string, encryptedUserDataEncryptionKey []byte, userKeyEncryptionKey []byte) (string, error) {
	if cryptoText == "" {
		return "", errors.New("Cipher text cannot be empty")
	}

	if len(encryptedUserDataEncryptionKey) == 0 {
		return "", errors.New("Encrypted DEK cannot be empty")
	}

	if len(userKeyEncryptionKey) == 0 || len(userKeyEncryptionKey) != 32 {
		return "", errors.New("Proper KEK is not found")
	}

	userDataEncryptionKey, err := DecryptUserDataEncryptionKey(userKeyEncryptionKey, encryptedUserDataEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("Cannot decrypt the DEK : %w", err)
	}

	data, err := base64.StdEncoding.DecodeString(cryptoText)
	if err != nil {
		return "", fmt.Errorf("Failed to convert the string to byte : %w", err)
	}

	block, err := aes.NewCipher(userDataEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("Failed to create block : %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("Failed to create GCM : %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("ciphertext too short")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("Failed to decrypt the data : %w", err)
	}

	return string(plaintext), nil
}

// Create the Encrypt Functions, that does all the necessary steps for the encryption :

func CraeteUserDataEncryptionKey(userID int) ([]byte, error) {
	// Get the KEK
	userKeyEncryptionKey, err := DeriveKeyEncryptionKey(userID)
	if err != nil {
		return nil, fmt.Errorf("Umable to generate the KEK : %w", err)
	}
	// Generate the DEK
	userDataEncryptionKey, err := GenerateRandomDataEncryptionKey()
	if err != nil {
		return nil, fmt.Errorf("Unable to generate the DEK : %w", err)
	}
	// Encrypt the DEK using KEK
	encryptedUserDataEncryptionKey, err := EncryptUserDataEncryptionKey(userKeyEncryptionKey, userDataEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("Unable to encrypt the DEK : %w", err)
	}
	// Return the Encrypted DEK

	return encryptedUserDataEncryptionKey, nil
}
func EncryptWithEnvelope(userID int, plaintext string, encryptedUserDataEncryptionKey []byte) (string, error) {
	userKeyEncryptionKey, err := DeriveKeyEncryptionKey(userID)
	if err != nil {
		return "", fmt.Errorf("Couldn't create KEK : %w", err)
	}

	userDataEncryptionKey, err := DecryptUserDataEncryptionKey(userKeyEncryptionKey, encryptedUserDataEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("Couldn't decrypt DEK : %w", err)
	}

	ciphertext, err := Encrypt(userDataEncryptionKey, plaintext)
	if err != nil {
		return "", fmt.Errorf("Couldn't create CipherText : %w", err)
	}

	return ciphertext, nil
}

func DecryptWithEnvelope(cipherText string, encryptedUserDataEncryptionKey []byte, userID int) (string, error) {
	userKeyEncryptionKey, err := DeriveKeyEncryptionKey(userID)
	if err != nil {
		return "", fmt.Errorf("Couldn't derive the KEK : %w", err)
	}

	res, err := Decrypt(cipherText, encryptedUserDataEncryptionKey, userKeyEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("Couldn't decrypt the cipher text: %w", err)
	}

	return res, nil
}
