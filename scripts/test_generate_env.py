import unittest
from unittest.mock import patch
from uuid import uuid4

import generate_env


class GenerateEnvTests(unittest.TestCase):
    def test_cloud_update_disables_auto_bootstrap_and_clears_credentials(self):
        output = generate_env.ROOT / f".test_generate_env_{uuid4().hex}"
        try:
            output.write_text(
                "JWT_SECRET=" + "a" * 64 + "\n"
                "POSTGRES_PASSWORD=" + "b" * 64 + "\n"
                "ADMIN_AUTO_BOOTSTRAP=true\n"
                "ADMIN_BOOTSTRAP_EMAIL=owner@example.test\n"
                "ADMIN_BOOTSTRAP_PASSWORD=long-admin-password\n",
                encoding="utf-8",
            )
            with patch.object(generate_env, "OUTPUT", output), patch.object(generate_env, "ask", side_effect=["2"]) as prompt:
                self.assertEqual(generate_env.main(update=True), 0)
            self.assertEqual(prompt.call_count, 1)
            content = output.read_text(encoding="utf-8")
            self.assertIn("ADMIN_AUTO_BOOTSTRAP=false\n", content)
            self.assertIn("ADMIN_BOOTSTRAP_EMAIL=\n", content)
            self.assertIn("ADMIN_BOOTSTRAP_PASSWORD=\n", content)
            self.assertNotIn("long-admin-password", content)
            self.assertIn("JWT_SECRET=" + "a" * 64 + "\n", content)
        finally:
            output.unlink(missing_ok=True)

    def test_local_generation_enables_auto_bootstrap(self):
        output = generate_env.ROOT / f".test_generate_env_{uuid4().hex}"
        try:
            with patch.object(generate_env, "OUTPUT", output), patch.object(generate_env, "ask", side_effect=["1", "owner@example.test"]) as prompt:
                self.assertEqual(generate_env.main(), 0)
            self.assertEqual(prompt.call_count, 2)
            content = output.read_text(encoding="utf-8")
            self.assertIn("ADMIN_AUTO_BOOTSTRAP=true\n", content)
            self.assertIn("ADMIN_BOOTSTRAP_EMAIL=owner@example.test\n", content)
            password = next(line.split("=", 1)[1] for line in content.splitlines() if line.startswith("ADMIN_BOOTSTRAP_PASSWORD="))
            self.assertRegex(password, r"^[0-9a-f]{48}$")
            self.assertIsNotNone(generate_env.PASSWORD.fullmatch(password))
        finally:
            output.unlink(missing_ok=True)

    def test_local_update_preserves_existing_admin_password(self):
        output = generate_env.ROOT / f".test_generate_env_{uuid4().hex}"
        try:
            output.write_text(
                "JWT_SECRET=" + "a" * 64 + "\n"
                "POSTGRES_PASSWORD=" + "b" * 64 + "\n"
                "ADMIN_BOOTSTRAP_EMAIL=owner@example.test\n"
                "ADMIN_BOOTSTRAP_PASSWORD=long-admin-password\n",
                encoding="utf-8",
            )
            with patch.object(generate_env, "OUTPUT", output), patch.object(generate_env, "ask", side_effect=["1", "owner@example.test"]):
                self.assertEqual(generate_env.main(update=True), 0)
            self.assertIn("ADMIN_BOOTSTRAP_PASSWORD=long-admin-password\n", output.read_text(encoding="utf-8"))
        finally:
            output.unlink(missing_ok=True)

    def test_new_cloud_generation_requires_only_mode_prompt(self):
        output = generate_env.ROOT / f".test_generate_env_{uuid4().hex}"
        try:
            with patch.object(generate_env, "OUTPUT", output), patch.object(generate_env, "ask", side_effect=["2"]) as prompt:
                self.assertEqual(generate_env.main(), 0)
            self.assertEqual(prompt.call_count, 1)
            content = output.read_text(encoding="utf-8")
            self.assertIn("PUBLIC_HOST=localhost\n", content)
            self.assertIn("ADMIN_AUTO_BOOTSTRAP=false\n", content)
            self.assertIn("ADMIN_BOOTSTRAP_EMAIL=\n", content)
            self.assertIn("ADMIN_BOOTSTRAP_PASSWORD=\n", content)
        finally:
            output.unlink(missing_ok=True)

    def test_template_values_are_filled_once(self):
        rendered = generate_env.render(
            generate_env.TEMPLATE.read_text(encoding="utf-8"),
            {
                "PUBLIC_HOST": "app.example.com",
                "WEBAUTHN_RP_ID": "app.example.com",
                "WEBAUTHN_ORIGIN": "https://app.example.com",
                "JWT_SECRET": "a" * 64,
                "POSTGRES_PASSWORD": "b" * 64,
                "ADMIN_BOOTSTRAP_EMAIL": "owner@example.test",
                "ADMIN_BOOTSTRAP_PASSWORD": "long-admin-password",
            },
        )
        self.assertEqual(rendered.count("ADMIN_BOOTSTRAP_EMAIL="), 1)
        self.assertEqual(rendered.count("ADMIN_BOOTSTRAP_PASSWORD="), 1)
        self.assertIn("WEBAUTHN_ORIGIN=https://app.example.com\n", rendered)
        self.assertIn("POSTGRES_PASSWORD=" + "b" * 64 + "\n", rendered)
        self.assertNotIn("# ADMIN_BOOTSTRAP_PASSWORD=", rendered)

    def test_old_commented_credentials_become_active(self):
        rendered = generate_env.render("# ADMIN_BOOTSTRAP_EMAIL=\n# ADMIN_BOOTSTRAP_PASSWORD=\n", {
            "ADMIN_BOOTSTRAP_EMAIL": "owner@example.test",
            "ADMIN_BOOTSTRAP_PASSWORD": "long-admin-password",
        })
        self.assertEqual(rendered, "ADMIN_BOOTSTRAP_EMAIL=owner@example.test\nADMIN_BOOTSTRAP_PASSWORD=long-admin-password\n")

    def test_password_matches_compose_and_bcrypt_limits(self):
        self.assertIsNotNone(generate_env.PASSWORD.fullmatch("a" * 72))
        self.assertIsNone(generate_env.PASSWORD.fullmatch("a" * 73))
        self.assertIsNone(generate_env.PASSWORD.fullmatch("password-with-$-interpolation"))


if __name__ == "__main__":
    unittest.main()
