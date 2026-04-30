from __future__ import annotations

import socket
from contextlib import contextmanager
from typing import Iterator

import paramiko

from app.core.security import decrypt_text
from app.db.models import Host
from app.services.ssh_keys import parse_private_key


def create_ssh_client(host: Host, timeout: int = 10) -> paramiko.SSHClient:
    client = paramiko.SSHClient()
    client.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    kwargs = {
        "hostname": host.address,
        "port": host.port,
        "username": host.username,
        "timeout": timeout,
        "banner_timeout": timeout,
        "auth_timeout": timeout,
    }
    if host.auth_type == "key":
        credential = host.credential
        key_text = decrypt_text(credential.private_key_enc) if credential else decrypt_text(host.private_key_enc)
        passphrase = decrypt_text(credential.passphrase_enc) if credential else None
        if not key_text:
            raise ValueError("private key is required")
        pkey = parse_private_key(key_text, passphrase)
        kwargs["pkey"] = pkey
    else:
        password = decrypt_text(host.password_enc)
        if not password:
            raise ValueError("password is required")
        kwargs["password"] = password
    client.connect(**kwargs)
    return client


@contextmanager
def ssh_client(host: Host, timeout: int = 10) -> Iterator[paramiko.SSHClient]:
    client = create_ssh_client(host, timeout=timeout)
    try:
        yield client
    finally:
        client.close()


def test_connection(host: Host) -> dict[str, str | bool]:
    try:
        with ssh_client(host, timeout=10) as client:
            _, stdout, stderr = client.exec_command("echo ok", timeout=10)
            out = stdout.read().decode(errors="replace").strip()
            err = stderr.read().decode(errors="replace").strip()
            return {"ok": out == "ok", "stdout": out, "stderr": err}
    except (socket.error, paramiko.SSHException, ValueError, Exception) as exc:
        return {"ok": False, "stdout": "", "stderr": str(exc)}
