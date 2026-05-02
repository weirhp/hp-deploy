package main

import (
	"os"
	"path/filepath"
	"strings"

	fernet "github.com/fernet/fernet-go"
)

func (a *app) fernetKey() (*fernet.Key, error) {
	if len(a.secretBytes) == 0 {
		raw, err := os.ReadFile(a.secretFile)
		if err != nil {
			if os.IsNotExist(err) {
				key := fernet.Key{}
				if err := key.Generate(); err != nil {
					return nil, err
				}
				if err := os.MkdirAll(filepath.Dir(a.secretFile), 0755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(a.secretFile, []byte(key.Encode()), 0600); err != nil {
					return nil, err
				}
				a.secretBytes = []byte(key.Encode())
			} else {
				return nil, err
			}
		} else {
			a.secretBytes = []byte(strings.TrimSpace(string(raw)))
		}
	}
	return fernet.DecodeKey(string(a.secretBytes))
}

func (a *app) encryptSecret(value string) *string {
	if value == "" {
		return nil
	}
	key, err := a.fernetKey()
	if err != nil {
		return &value
	}
	token, err := fernet.EncryptAndSign([]byte(value), key)
	if err != nil {
		return &value
	}
	out := string(token)
	return &out
}

func (a *app) decryptSecretPtr(value *string) string {
	if value == nil || *value == "" {
		return ""
	}
	return a.decryptSecret(*value)
}

func (a *app) decryptSecret(value string) string {
	if value == "" {
		return ""
	}
	if !strings.HasPrefix(value, "gAAAAA") {
		return value
	}
	key, err := a.fernetKey()
	if err != nil {
		return value
	}
	raw := fernet.VerifyAndDecrypt([]byte(value), 0, []*fernet.Key{key})
	if raw == nil {
		return value
	}
	return string(raw)
}
