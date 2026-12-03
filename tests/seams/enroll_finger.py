#!/usr/bin/env python3
"""Enrolls one fingerprint on the running Android emulator the way a person does it in
Settings: a PIN for the screen lock (Android enrolls a fingerprint only behind one), then
Settings' fingerprint enrollment, its PIN check answered, its buttons pressed, and the
emulator's sensor touched through its console (adb emu finger touch 1) until Settings says
the fingerprint is added. Reads each screen with uiautomator. Exit 1 if it never is.

  enroll_finger.py PIN ROUNDS
"""
import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

# The buttons that move enrollment on; "No thanks", "Do it later" and "Cancel" are not among them.
PRESS = re.compile(r"^(I agree|Agree|More|Next|Start|Continue|OK|Done)$", re.I)


def adb(*args):
    return subprocess.run(["adb", *args], capture_output=True, text=True).stdout


def screen():
    adb("shell", "uiautomator", "dump", "/sdcard/plebian-ui.xml")
    x = adb("shell", "cat", "/sdcard/plebian-ui.xml")
    try:
        return ET.fromstring(x[x.index("<?xml"):])
    except (ValueError, ET.ParseError):
        return None


def tap(node):
    x1, y1, x2, y2 = map(int, re.findall(r"\d+", node.get("bounds", "")))
    adb("shell", "input", "tap", str((x1 + x2) // 2), str((y1 + y2) // 2))


def main(pin, rounds):
    adb("shell", "svc", "power", "stayon", "true")  # a screen that turns off locks behind the PIN
    adb("shell", "locksettings", "set-pin", pin)
    adb("shell", "am", "start", "-a", "android.settings.FINGERPRINT_ENROLL")
    texts = []
    for _ in range(rounds):
        time.sleep(1)
        root = screen()
        if root is None:
            continue
        nodes = list(root.iter("node"))
        texts = [n.get("text", "") for n in nodes if n.get("text")]
        if any(re.search(r"isn't responding$", t) for t in texts):
            # Another app's ANR dialog (app run 46727301417: "Pixel Launcher isn't responding")
            # covers Settings and takes every touch; Wait leaves that app running, and
            # enrollment is started again in case the dialog came up before it had the screen.
            for n in nodes:
                if n.get("text", "") == "Wait":
                    tap(n)
            adb("shell", "am", "start", "-a", "android.settings.FINGERPRINT_ENROLL")
            continue
        if any(re.search(r"fingerprint added", t, re.I) for t in texts):
            for n in nodes:
                if n.get("text", "").lower() == "done":
                    tap(n)
            print("enrolled")
            return 0
        if any(n.get("password") == "true" for n in nodes):
            adb("shell", "input", "text", pin)
            adb("shell", "input", "keyevent", "66")
            continue
        press = [n for n in nodes if PRESS.match(n.get("text", "")) and n.get("enabled") == "true"]
        if press:
            tap(press[-1])
            continue
        adb("emu", "finger", "touch", "1")
        time.sleep(0.5)
        adb("emu", "finger", "remove", "1")
    print(f"no fingerprint enrolled; the last screen read: {texts}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1], int(sys.argv[2])))
