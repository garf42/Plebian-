# plebian-omi-firmware.json, as firmware/build.sh writes it:
#
#   python3 -I -B firmware/meta.py TAG COMMIT MODEL FIRMWARE POLICY > plebian-omi-firmware.json
#
# The Omi tag, the commit built, the DIS model and firmware revision the package is for, and
# "bootloaders": the bootloaders a pendant may run to be offered the package, the tag's CV1
# bootloader policy's approved_boot_sha256 in its order (POLICY: the tag's
# omi/firmware/bootloader/cv1-bootloader-policy.json). A policy naming no bootloader, or one
# that is not a SHA-256 written as 64 lowercase hex characters (the 32-byte digest the
# pendant's 19B10043 characteristic carries, omi/firmware/docs/gatt-map.md "Installed
# bootloader identity"), writes nothing and fails.
import json
import re
import sys

tag, commit, model, firmware, policy = sys.argv[1:]
with open(policy) as f:
    boot = json.load(f).get("approved_boot_sha256")
if not isinstance(boot, list) or not boot or not all(isinstance(d, str) and re.fullmatch("[0-9a-f]{64}", d) for d in boot):
    sys.exit(f"{policy}: approved_boot_sha256 is {boot!r}, not a list of SHA-256 digests in lowercase hex")
print(json.dumps({"tag": tag, "commit": commit, "model": model, "firmware": firmware, "bootloaders": boot}, separators=(",", ":")))
