package main

import (
	"fmt"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
)

type sshHost struct {
	ID           int
	Name         string
	Address      string
	Port         int
	Username     string
	AuthType     string
	Password     string
	PrivateKey   string
	Passphrase   string
	CredentialID int
}

func (a *app) sshHost(id int) (sshHost, error) {
	var h sshHost
	var credentialID *int
	var password, privateKey *string
	err := a.db.QueryRow(`SELECT id, name, address, port, username, auth_type, credential_id, password_enc, private_key_enc FROM hosts WHERE id=?`, id).Scan(&h.ID, &h.Name, &h.Address, &h.Port, &h.Username, &h.AuthType, &credentialID, &password, &privateKey)
	if err != nil {
		return h, err
	}
	if credentialID != nil {
		h.CredentialID = *credentialID
		var key, passphrase *string
		_ = a.db.QueryRow(`SELECT private_key_enc, passphrase_enc FROM ssh_keys WHERE id=?`, *credentialID).Scan(&key, &passphrase)
		if key != nil {
			h.PrivateKey = a.decryptSecret(*key)
		}
		if passphrase != nil {
			h.Passphrase = a.decryptSecret(*passphrase)
		}
	}
	if privateKey != nil && *privateKey != "" {
		h.PrivateKey = a.decryptSecret(*privateKey)
	}
	if password != nil {
		h.Password = a.decryptSecret(*password)
	}
	return h, nil
}

func (h sshHost) dial() (*ssh.Client, error) {
	auth, err := h.authMethods()
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            h.Username,
		Auth:            auth,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         12 * time.Second,
	}
	address := net.JoinHostPort(h.Address, fmt.Sprintf("%d", h.Port))
	return ssh.Dial("tcp", address, cfg)
}

func (h sshHost) authMethods() ([]ssh.AuthMethod, error) {
	if h.AuthType == "key" {
		if h.PrivateKey == "" {
			return nil, fmt.Errorf("SSH key is required")
		}
		var signer ssh.Signer
		var err error
		if h.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(h.PrivateKey), []byte(h.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(h.PrivateKey))
		}
		if err != nil {
			return nil, err
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}
	if h.Password == "" {
		return nil, fmt.Errorf("SSH password is required")
	}
	return []ssh.AuthMethod{ssh.Password(h.Password)}, nil
}
