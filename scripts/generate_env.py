#!/usr/bin/env python3
"""Create a Compose .env with generated secrets and minimal prompts."""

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
PASSWORD = re.compile(r"^[A-Za-z0-9@%+=:,._!?/-]{16,72}$")
INVALID_ADMIN_PASSWORDS = {"replaceWithAtLeast12Characters", "development-admin-change-me"}


def ask(prompt, validator, message):
    while True:
        value = input(prompt).strip()
        if validator(value):
            return value
        print(message, file=sys.stderr)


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
    source = (OUTPUT if update else TEMPLATE).read_text(encoding="utf-8")
    mode = ask("Environment: local [1] or cloud [2]? ", lambda v: v in ("1", "2"), "Enter 1 or 2.")
    existing_host = re.search(r"^PUBLIC_HOST=(.*)$", source, re.MULTILINE)
    host = "localhost"
    if mode == "2" and update and existing_host and existing_host.group(1).strip():
        host = existing_host.group(1).strip()
    values = {
        "PUBLIC_HOST": host,
        "WEBAUTHN_RP_ID": host,
        "WEBAUTHN_ORIGIN": f"https://{host}",
        "ADMIN_AUTO_BOOTSTRAP": "true" if mode == "1" else "false",
        "ADMIN_BOOTSTRAP_EMAIL": "",
        "ADMIN_BOOTSTRAP_PASSWORD": "",
    }
    generated_admin_password = None
    if mode == "1":
        values["ADMIN_BOOTSTRAP_EMAIL"] = ask("Initial admin email: ", lambda v: bool(EMAIL.fullmatch(v)) and ".." not in v, "Enter a valid email address.").lower()
        existing_password = re.search(r"^ADMIN_BOOTSTRAP_PASSWORD=(.*)$", source, re.MULTILINE) if update else None
        password = existing_password.group(1).strip() if existing_password else ""
        if PASSWORD.fullmatch(password) and password not in INVALID_ADMIN_PASSWORDS:
            values["ADMIN_BOOTSTRAP_PASSWORD"] = password
        else:
            generated_admin_password = secrets.token_hex(24)
            values["ADMIN_BOOTSTRAP_PASSWORD"] = generated_admin_password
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
    if generated_admin_password:
        print(f"Generated initial admin password: {generated_admin_password}")
        print("Save it now. Existing administrator passwords are not changed by updating .env.")
    if mode == "2":
        print("Automatic owner creation is off. Run bootstrap-owner once before starting the admin service.")
        if host == "localhost":
            print("Set PUBLIC_HOST, WEBAUTHN_RP_ID, and WEBAUTHN_ORIGIN in .env before cloud deployment.")
    return 0


if __name__ == "__main__":
    if len(sys.argv) > 2 or (len(sys.argv) == 2 and sys.argv[1] != "--update"):
        raise SystemExit("Usage: python3 scripts/generate_env.py [--update]")
    raise SystemExit(main(update=len(sys.argv) == 2))
