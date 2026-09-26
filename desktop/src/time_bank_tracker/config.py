from __future__ import annotations

import os
from pathlib import Path
from urllib.parse import urlparse


DEFAULT_SERVER_URL = "https://localhost"


def server_url() -> str:
    """Return the deployment-controlled server URL."""
    configured = os.environ.get("TIME_BANK_SERVER_URL", "").strip()
    return (configured or DEFAULT_SERVER_URL).rstrip("/")


def tls_ca_file(url: str) -> str | None:
    """Return an optional additional CA without disabling TLS verification.

    Production HTTPS uses the normal trust store. A source checkout pointed at
    local Compose may automatically add the ignored development CA.
    """
    configured = os.environ.get("TIME_BANK_TLS_CA_FILE", "").strip()
    if configured:
        return configured

    parsed = urlparse(url)
    if parsed.scheme != "https" or parsed.hostname not in {"localhost", "127.0.0.1", "::1"}:
        return None

    source_root = Path(__file__).resolve().parents[3]
    for root in (source_root, Path.cwd()):
        candidate = root / "deploy" / "nginx" / "certs" / "dev-ca.crt"
        if candidate.is_file():
            return str(candidate)
    return None
