"""Finds a text on the emulator's screen (uiautomator dump) and taps it.

    python3 ui.py tap TEXT [TEXT...]     tap the first node showing one of the texts
    python3 ui.py has TEXT [TEXT...]     exit 0 if one of the texts is on screen
"""
import re
import subprocess
import sys
import xml.etree.ElementTree as ET


def dump():
    # uiautomator waits for the screen to go idle; give up after a while
    # rather than hang the run (the caller retries).
    try:
        subprocess.run(["adb", "shell", "uiautomator", "dump", "--compressed", "/sdcard/ui.xml"],
                       capture_output=True, timeout=15)
        out = subprocess.run(["adb", "exec-out", "cat", "/sdcard/ui.xml"],
                             capture_output=True, timeout=15).stdout
    except subprocess.TimeoutExpired:
        print("ui.py: uiautomator dump timed out", file=sys.stderr)
        return None
    try:
        return ET.fromstring(out)
    except ET.ParseError:
        return None


def find(root, texts):
    if root is None:
        return None
    for node in root.iter("node"):
        if node.get("text") in texts or node.get("content-desc") in texts:
            return node
    return None


def main():
    cmd, texts = sys.argv[1], sys.argv[2:]
    node = find(dump(), texts)
    if node is None:
        sys.exit(1)
    if cmd == "tap":
        x1, y1, x2, y2 = map(int, re.findall(r"\d+", node.get("bounds")))
        subprocess.run(["adb", "shell", "input", "tap", str((x1 + x2) // 2), str((y1 + y2) // 2)], check=True)


if __name__ == "__main__":
    main()
