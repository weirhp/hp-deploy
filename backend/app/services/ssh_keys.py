from __future__ import annotations

import base64
import hashlib
import io

import paramiko
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ed25519


def parse_private_key(private_key: str, passphrase: str | None = None) -> paramiko.PKey:
    errors: list[str] = []
    key_classes = [paramiko.RSAKey, paramiko.ECDSAKey, paramiko.Ed25519Key]
    dss_key = getattr(paramiko, "DSSKey", None)
    if dss_key:
        key_classes.append(dss_key)
    for cls in key_classes:
        try:
            return cls.from_private_key(io.StringIO(private_key), password=passphrase or None)
        except Exception as exc:
            errors.append(str(exc))
    raise ValueError(errors[-1] if errors else "Invalid private key")


def public_key_from_private(private_key: str, passphrase: str | None = None) -> tuple[str, str]:
    key = parse_private_key(private_key, passphrase)
    public_key = f"{key.get_name()} {key.get_base64()}"
    digest = hashlib.sha256(key.asbytes()).digest()
    fingerprint = "SHA256:" + base64.b64encode(digest).decode("ascii").rstrip("=")
    return public_key, fingerprint


def generate_key_pair(key_type: str = "ed25519", bits: int = 2048) -> tuple[str, str, str]:
    key_type = key_type.lower()
    out = io.StringIO()
    if key_type == "rsa":
        key = paramiko.RSAKey.generate(bits)
        key.write_private_key(out)
        private_key = out.getvalue()
    elif key_type == "ed25519":
        key = ed25519.Ed25519PrivateKey.generate()
        private_key = key.private_bytes(
            encoding=serialization.Encoding.PEM,
            format=serialization.PrivateFormat.OpenSSH,
            encryption_algorithm=serialization.NoEncryption(),
        ).decode("utf-8")
    else:
        raise ValueError("Unsupported key type")
    public_key, fingerprint = public_key_from_private(private_key)
    return private_key, public_key, fingerprint
