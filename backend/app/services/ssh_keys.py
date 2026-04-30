from __future__ import annotations

import base64
import hashlib
import io

import paramiko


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


def generate_key_pair(bits: int = 2048) -> tuple[str, str, str]:
    out = io.StringIO()
    key = paramiko.RSAKey.generate(bits)
    key.write_private_key(out)
    private_key = out.getvalue()
    public_key, fingerprint = public_key_from_private(private_key)
    return private_key, public_key, fingerprint
