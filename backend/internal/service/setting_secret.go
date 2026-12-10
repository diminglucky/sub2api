package service

import (
	"errors"
	"strings"
)

const encryptedSettingSecretPrefix = "enc:v1:"

func encryptSettingSecret(encryptor SecretEncryptor, plaintext string) (string, error) {
	plaintext = strings.TrimSpace(plaintext)
	if plaintext == "" {
		return "", nil
	}
	if encryptor == nil {
		return "", errors.New("secret encryption is not configured")
	}
	ciphertext, err := encryptor.Encrypt(plaintext)
	if err != nil {
		return "", err
	}
	return encryptedSettingSecretPrefix + ciphertext, nil
}

// decryptSettingSecret accepts legacy plaintext values during migration, but
// any value written through the admin UI uses the enc:v1: prefix.
func decryptSettingSecret(encryptor SecretEncryptor, stored string) (string, error) {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return "", nil
	}
	if !strings.HasPrefix(stored, encryptedSettingSecretPrefix) {
		return stored, nil
	}
	if encryptor == nil {
		return "", errors.New("secret encryption is not configured")
	}
	return encryptor.Decrypt(strings.TrimPrefix(stored, encryptedSettingSecretPrefix))
}
