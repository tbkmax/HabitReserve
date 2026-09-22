import unittest
from unittest.mock import patch

from time_bank_tracker import hotkeys


class HotkeyTests(unittest.TestCase):
    def test_registration_and_cleanup_use_the_main_window_handle(self):
        user32 = hotkeys.ctypes.windll.user32
        with (
            patch.object(user32, "RegisterHotKey", return_value=1) as register,
            patch.object(user32, "UnregisterHotKey", return_value=1) as unregister,
        ):
            manager = hotkeys.WindowsHotkeys(1234)
            manager.register("Ctrl+Alt+W", "Ctrl+Alt+P")
            manager.clear()

        self.assertEqual(register.call_count, 2)
        self.assertEqual(unregister.call_count, 2)
        self.assertEqual(register.call_args_list[0].args[0].value, 1234)
        self.assertEqual(unregister.call_args_list[0].args[0].value, 1234)


if __name__ == "__main__":
    unittest.main()
