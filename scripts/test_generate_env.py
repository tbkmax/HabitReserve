import unittest

import generate_env


class GenerateEnvTests(unittest.TestCase):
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
