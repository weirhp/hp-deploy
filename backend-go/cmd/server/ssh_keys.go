package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/crypto/ssh"
)

func (a *app) listSSHKeys(w http.ResponseWriter, r *http.Request, admin user) {
	writeRows(w, a.db, `SELECT id, name, public_key, fingerprint, description, created_at FROM ssh_keys ORDER BY id DESC`, []string{"id", "name", "public_key", "fingerprint", "description", "created_at"})
}

func (a *app) createSSHKey(w http.ResponseWriter, r *http.Request, admin user) {
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	pub, fp := publicKeyFromPrivate(str(in["private_key"]))
	res, err := a.db.Exec(`INSERT INTO ssh_keys(name, private_key_enc, passphrase_enc, public_key, fingerprint, description) VALUES(?, ?, ?, ?, ?, ?)`, str(in["name"]), a.encryptSecret(str(in["private_key"])), a.encryptSecret(str(in["passphrase"])), pub, fp, nullableStr(in["description"]))
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	a.audit(&admin.ID, "create_ssh_key", "ssh_keys", map[string]any{"name": in["name"]})
	writeOne(w, a.db, `SELECT id, name, public_key, fingerprint, description, created_at FROM ssh_keys WHERE id=?`, []string{"id", "name", "public_key", "fingerprint", "description", "created_at"}, id)
}

func (a *app) generateSSHKey(w http.ResponseWriter, r *http.Request, admin user) {
	var in struct {
		Name        string  `json:"name"`
		Type        string  `json:"type"`
		Description *string `json:"description"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	privateKey, publicKey, fingerprint, err := generateKey(defaultStr(in.Type, "ed25519"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	res, err := a.db.Exec(`INSERT INTO ssh_keys(name, private_key_enc, public_key, fingerprint, description) VALUES(?, ?, ?, ?, ?)`, in.Name, a.encryptSecret(privateKey), publicKey, fingerprint, in.Description)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	row := rowMap(a.db, `SELECT id, name, public_key, fingerprint, description, created_at FROM ssh_keys WHERE id=?`, []string{"id", "name", "public_key", "fingerprint", "description", "created_at"}, id)
	row["private_key"] = privateKey
	a.audit(&admin.ID, "create_ssh_key", "ssh_keys", map[string]any{"name": in.Name, "generated": true})
	writeJSON(w, 200, row)
}

func (a *app) updateSSHKey(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	var in map[string]any
	if !decodeJSON(w, r, &in) {
		return
	}
	if privateKey := str(in["private_key"]); privateKey != "" {
		pub, fp := publicKeyFromPrivate(privateKey)
		_, _ = a.db.Exec(`UPDATE ssh_keys SET private_key_enc=?, public_key=?, fingerprint=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, a.encryptSecret(privateKey), pub, fp, id)
	}
	_, _ = a.db.Exec(`UPDATE ssh_keys SET name=COALESCE(?, name), passphrase_enc=COALESCE(?, passphrase_enc), description=COALESCE(?, description), updated_at=CURRENT_TIMESTAMP WHERE id=?`, nullableStr(in["name"]), a.encryptSecret(str(in["passphrase"])), nullableStr(in["description"]), id)
	a.audit(&admin.ID, "update_ssh_key", "ssh_keys", map[string]any{"key_id": id})
	writeOne(w, a.db, `SELECT id, name, public_key, fingerprint, description, created_at FROM ssh_keys WHERE id=?`, []string{"id", "name", "public_key", "fingerprint", "description", "created_at"}, id)
}

func (a *app) deleteSSHKey(w http.ResponseWriter, r *http.Request, admin user) {
	id := pathInt(r, "id")
	_, _ = a.db.Exec(`DELETE FROM ssh_keys WHERE id=?`, id)
	a.audit(&admin.ID, "delete_ssh_key", "ssh_keys", map[string]any{"key_id": id})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func generateKey(kind string) (string, string, string, error) {
	switch strings.ToLower(kind) {
	case "rsa", "id_rsa":
		key, err := rsa.GenerateKey(rand.Reader, 4096)
		if err != nil {
			return "", "", "", err
		}
		privatePEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		pub, err := ssh.NewPublicKey(&key.PublicKey)
		if err != nil {
			return "", "", "", err
		}
		return string(privatePEM), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))), ssh.FingerprintSHA256(pub), nil
	case "ed25519", "id_ed25519", "":
		pubRaw, privRaw, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return "", "", "", err
		}
		privateDER, err := x509.MarshalPKCS8PrivateKey(privRaw)
		if err != nil {
			return "", "", "", err
		}
		privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})
		pub, err := ssh.NewPublicKey(pubRaw)
		if err != nil {
			return "", "", "", err
		}
		return string(privatePEM), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))), ssh.FingerprintSHA256(pub), nil
	default:
		return "", "", "", fmt.Errorf("不支持的密钥类型: %s", kind)
	}
}

func publicKeyFromPrivate(privateKey string) (string, string) {
	signer, err := ssh.ParsePrivateKey([]byte(privateKey))
	if err != nil {
		return "", ""
	}
	pub := signer.PublicKey()
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))), ssh.FingerprintSHA256(pub)
}
