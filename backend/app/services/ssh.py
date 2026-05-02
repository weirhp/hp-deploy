from __future__ import annotations

import socket
from contextlib import contextmanager
from typing import Iterator

import paramiko

from app.core.security import decrypt_text
from app.db.models import Host
from app.services.ssh_keys import parse_private_key


def create_ssh_client(host: Host, timeout: int = 10) -> paramiko.SSHClient:
    bastion_client = None
    sock = None
    if host.bastion_host:
        bastion_client = create_ssh_client(host.bastion_host, timeout=timeout)
        transport = bastion_client.get_transport()
        if not transport:
            bastion_client.close()
            raise ValueError("bastion transport is not available")
        sock = transport.open_channel(
            "direct-tcpip",
            (host.address, host.port),
            ("127.0.0.1", 0),
        )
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
    if sock is not None:
        kwargs["sock"] = sock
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
    try:
        client.connect(**kwargs)
    except Exception:
        client.close()
        if bastion_client is not None:
            bastion_client.close()
        raise
    if bastion_client is not None:
        client._hp_bastion_client = bastion_client
    return client


@contextmanager
def ssh_client(host: Host, timeout: int = 10) -> Iterator[paramiko.SSHClient]:
    client = create_ssh_client(host, timeout=timeout)
    try:
        yield client
    finally:
        client.close()
        bastion_client = getattr(client, "_hp_bastion_client", None)
        if bastion_client is not None:
            bastion_client.close()


def test_connection(host: Host) -> dict[str, str | bool]:
    try:
        with ssh_client(host, timeout=10) as client:
            _, stdout, stderr = client.exec_command("echo ok", timeout=10)
            out = stdout.read().decode(errors="replace").strip()
            err = stderr.read().decode(errors="replace").strip()
            via = f" via bastion {host.bastion_host.name}" if host.bastion_host else ""
            return {"ok": out == "ok", "stdout": out, "stderr": err, "bastion": bool(host.bastion_host), "message": f"target connected{via}"}
    except (socket.error, paramiko.SSHException, ValueError, Exception) as exc:
        return {"ok": False, "stdout": "", "stderr": str(exc)}
