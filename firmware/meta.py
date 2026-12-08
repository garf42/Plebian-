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
# bootloader identity"), or whose digests are not of what the pendant measures (REGION),
# writes nothing and fails.
import json
import re
import sys

# The app compares the policy's digests with the pendant's 19B10043 reading, so both must
# digest the same bytes. At the tag: the policy's format is schema_version 1 (the keys read
# here); the pendant hashes the 65536 bytes from address 0 (omi/firmware/omi/src/boot_identity.h
# OMI_BOOT_IDENTITY_REGION_SIZE 65536U; boot_identity.c omi_boot_identity_status_packet, start
# zero; boot_identity_zephyr.c BUILD_ASSERT PM_MCUBOOT_ADDRESS == 0; gatt-map.md offsets 4 and
# 8: start exactly zero, length exactly 65536) as its flash reads them, and the policy's
# digests are of that region with unwritten bytes as 0xff (omi/firmware/scripts/ci/
# cv1_bootloader.py BOOT_END 0x10000, boot_bytes `memory.get(address, 0xff)`; docs/
# cv1-bootloader.md "Hash the entire [0, 0x10000) region, filling holes with 0xff"), as
# erased flash reads.
REGION = {"schema_version": 1, "region_start": 0, "region_end": 65536, "fill": 255}

tag, commit, model, firmware, policy = sys.argv[1:]
with open(policy) as f:
    p = json.load(f)
measures = {k: p.get(k) for k in REGION}
if any(type(v) is not int or v != REGION[k] for k, v in measures.items()):
    sys.exit(f"{policy}: its digests measure {measures!r}, not what the pendant's 19B10043 reading measures, {REGION!r}")
boot = p.get("approved_boot_sha256")
if not isinstance(boot, list) or not boot or not all(isinstance(d, str) and re.fullmatch("[0-9a-f]{64}", d) for d in boot):
    sys.exit(f"{policy}: approved_boot_sha256 is {boot!r}, not a list of SHA-256 digests in lowercase hex")
print(json.dumps({"tag": tag, "commit": commit, "model": model, "firmware": firmware, "bootloaders": boot}, separators=(",", ":")))
