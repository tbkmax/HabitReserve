import os
import unittest
from unittest.mock import patch

from time_bank_tracker.config import DEFAULT_SERVER_URL, server_url, tls_ca_file


class ConfigurationTests(unittest.TestCase):
    def test_default_server_uses_https_proxy(self):
        with patch.dict(os.environ, {}, clear=True):
            self.assertEqual(server_url(), DEFAULT_SERVER_URL)
            self.assertEqual(DEFAULT_SERVER_URL, "https://localhost")

    def test_environment_server_url_is_normalized(self):
        with patch.dict(os.environ, {"TIME_BANK_SERVER_URL": " https://time.example/ "}, clear=True):
            self.assertEqual(server_url(), "https://time.example")

    def test_explicit_ca_file_wins(self):
        with patch.dict(os.environ, {"TIME_BANK_TLS_CA_FILE": "C:/certs/local-ca.crt"}, clear=True):
            self.assertEqual(tls_ca_file("https://localhost"), "C:/certs/local-ca.crt")

    def test_production_host_does_not_use_development_ca(self):
        with patch.dict(os.environ, {}, clear=True):
            self.assertIsNone(tls_ca_file("https://time.example"))


if __name__ == "__main__":
    unittest.main()
