package models

type KeyDetails struct {
	KeyID                          int    `json:"key_id"`
	EncryptedUserDataEncryptionKey []byte `json:"encrypted_DEK"`
	KekVersion                     int    `json:"kek_version"`
}
