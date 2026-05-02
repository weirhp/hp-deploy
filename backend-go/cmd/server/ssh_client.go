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
	IsBastion    bool
	Bastion      *sshHost
}

func (a *app) sshHost(id int) (sshHost, error) {
	return a.sshHostWithDepth(id, 0)
}

func (a *app) sshHostWithDepth(id, depth int) (sshHost, error) {
	var h sshHost
	if depth > 1 {
		return h, fmt.Errorf("nested bastion hosts are not supported")
	}
	var credentialID, bastionID *int
	var password, privateKey *string
	err := a.db.QueryRow(`SELECT id, name, address, port, username, auth_type, credential_id, password_enc, private_key_enc, is_bastion, bastion_host_id FROM hosts WHERE id=?`, id).Scan(&h.ID, &h.Name, &h.Address, &h.Port, &h.Username, &h.AuthType, &credentialID, &password, &privateKey, &h.IsBastion, &bastionID)
	if err != nil {
		return h, err
	}
	if bastionID != nil {
		if h.IsBastion {
			return h, fmt.Errorf("bastion hosts cannot use another bastion")
		}
		bastion, err := a.sshHostWithDepth(*bastionID, depth+1)
		if err != nil {
			return h, err
		}
		if !bastion.IsBastion || bastion.Bastion != nil {
			return h, fmt.Errorf("selected host is not an available bastion")
		}
		h.Bastion = &bastion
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

func (h sshHost) dial() (*ssh.Client, func(), error) {
	auth, err := h.authMethods()
	if err != nil {
		return nil, nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            h.Username,
		Auth:            auth,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         12 * time.Second,
	}
	address := net.JoinHostPort(h.Address, fmt.Sprintf("%d", h.Port))
	if h.Bastion == nil {
		client, err := ssh.Dial("tcp", address, cfg)
		if err != nil {
			return nil, nil, err
		}
		return client, func() { _ = client.Close() }, nil
	}
	bastionClient, bastionClose, err := h.Bastion.dial()
	if err != nil {
		return nil, nil, err
	}
	conn, err := bastionClient.Dial("tcp", address)
	if err != nil {
		bastionClose()
		return nil, nil, err
	}
	targetConn, chans, reqs, err := ssh.NewClientConn(conn, address, cfg)
	if err != nil {
		_ = conn.Close()
		bastionClose()
		return nil, nil, err
	}
	client := ssh.NewClient(targetConn, chans, reqs)
	return client, func() {
		_ = client.Close()
		bastionClose()
	}, nil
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
