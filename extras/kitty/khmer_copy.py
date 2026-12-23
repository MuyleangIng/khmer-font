# Copies the selection as normal Khmer. Add to kitty.conf:
#   map ctrl+shift+c kitten khmer_copy.py
import os
import shutil
import subprocess

from kittens.tui.handler import result_handler


def main(args):
    pass


@result_handler(no_ui=True)
def handle_result(args, answer, target_window_id, boss):
    from kitty.clipboard import set_clipboard_string

    window = boss.window_id_map.get(target_window_id)
    text = window.text_for_selection() if window else ""
    if not text:
        return
    # kitty may not have the shell's PATH, so look in the install folder first.
    program = os.path.expanduser("~/.local/share/khmer-font/bin/khmer-font")
    if not os.access(program, os.X_OK):
        program = shutil.which("khmer-font")
    if program:
        try:
            text = subprocess.run(
                [program, "decode"], input=text.encode(), capture_output=True, check=True, timeout=5
            ).stdout.decode()
        except (OSError, subprocess.SubprocessError):
            pass  # copy what is selected, as kitty would
    set_clipboard_string(text)
