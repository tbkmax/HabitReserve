#!/usr/bin/env python3
"""Interactively create a Compose .env for a local or single-host deployment."""

import getpass
import os
from pathlib import Path
import re
import secrets
import sys
import tempfile


ROOT = Path(__file__).resolve().parent.parent
TEMPLATE = ROOT / ".env.example"
OUTPUT = ROOT / ".env"
EMAIL = re.compile(r"^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$")
HOST = re.compile(r"^(?=.{1,253}$)[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?$")
PASSWORD = re.compile(r"^[A-Za-z0-9@%+=:,._!?/-]{16,72}$")


def ask(prompt, validator, message):
    while True:
        value = input(prompt).strip()
        if validator(value):
            return value
        print(message, file=sys.stderr)


def ask_password():
    while True:
        value = getpass.getpass("Initial admin password (at least 16 characters): ")
        if not PASSWORD.fullmatch(value):
            print("Use 16 to 72 characters from letters, digits, and @%+=:,._!?/- (Compose-safe).", file=sys.stderr)
            continue
        if value != getpass.getpass("Repeat admin password: "):
            print("Passwords did not match.", file=sys.stderr)
            continue
        return value


def render(template, values):
    lines = []
    seen = set()
    for line in template.splitlines():
        match = re.match(r"^#?\s*([A-Z][A-Z0-9_]*)=", line)
        if match and match.group(1) in values:
            key = match.group(1)
            lines.append(f"{key}={values[key]}")
            seen.add(key)
        else:
            lines.append(line)
    for key in sorted(values.keys() - seen):
        lines.append(f"{key}={values[key]}")
    return "\n".join(lines) + "\n"


def main(update=False):
    if OUTPUT.exists() != update:
        action = "Use --update to preserve existing database and JWT secrets." if OUTPUT.exists() else "No .env exists to update."
        print(action, file=sys.stderr)
        return 1
    mode = ask("Environment: local [1] or cloud [2]? ", lambda v: v in ("1", "2"), "Enter 1 or 2.")
    host = "localhost" if mode == "1" else ask(
        "Public hostname (no scheme or path): ",
        lambda v: bool(HOST.fullmatch(v)) and "." in v and ".." not in v,
        "Enter a DNS hostname, for example app.example.com.",
    )
    values = {
        "PUBLIC_HOST": host,
        "WEBAUTHN_RP_ID": host,
        "WEBAUTHN_ORIGIN": f"https://{host}",
        "ADMIN_AUTO_BOOTSTRAP": "true" if mode == "1" else "false",
        "ADMIN_BOOTSTRAP_EMAIL": "",
        "ADMIN_BOOTSTRAP_PASSWORD": "",
    }
    if mode == "1":
        values["ADMIN_BOOTSTRAP_EMAIL"] = ask("Initial admin email: ", lambda v: bool(EMAIL.fullmatch(v)) and ".." not in v, "Enter a valid email address.").lower()
        values["ADMIN_BOOTSTRAP_PASSWORD"] = ask_password()
    source = (OUTPUT if update else TEMPLATE).read_text(encoding="utf-8")
    if update:
        for key in ("JWT_SECRET", "POSTGRES_PASSWORD"):
            match = re.search(rf"^{key}=(.*)$", source, re.MULTILINE)
            if not match or not match.group(1).strip():
                print(f"Existing {key} is empty; fix it before updating.", file=sys.stderr)
                return 1

        if not re.search(r"^GRAFANA_ADMIN_PASSWORD=\S+", source, re.MULTILINE):
            values["GRAFANA_ADMIN_PASSWORD"] = secrets.token_hex(24)
    else:
        values.update({
            "JWT_SECRET": secrets.token_hex(32),
            "POSTGRES_PASSWORD": secrets.token_hex(32),
            "GRAFANA_ADMIN_PASSWORD": secrets.token_hex(24),
            "DATABASE_URL": "",  # Compose constructs its own URL inside each container.
        })
    content = render(source, values)
    if update:
        fd, temporary = tempfile.mkstemp(prefix=".env.", dir=OUTPUT.parent)
        try:
            with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as stream:
                stream.write(content)
            os.replace(temporary, OUTPUT)
        finally:
            if os.path.exists(temporary):
                os.unlink(temporary)
    else:
        fd = os.open(OUTPUT, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as stream:
            stream.write(content)
    print(f"{'Updated' if update else 'Created'} {OUTPUT}. Keep it private; it contains database and JWT secrets.")
    if mode == "2":
        print("Automatic owner creation is off. Run bootstrap-owner once before starting the admin service.")
    return 0


if __name__ == "__main__":
    if len(sys.argv) > 2 or (len(sys.argv) == 2 and sys.argv[1] != "--update"):
        raise SystemExit("Usage: python3 scripts/generate_env.py [--update]")
    raise SystemExit(main(update=len(sys.argv) == 2))
