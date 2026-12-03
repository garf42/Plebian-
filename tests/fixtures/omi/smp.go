package omi

// SMP (mcumgr) as the CV1 firmware serves it over Bluetooth, and the overwrite-only MCUboot
// beneath it: the phone's firmware update. Sources: Zephyr 3.7 as NCS v2.9.0 carries it
// (subsys/mgmt/mcumgr: transport/smp_bt.c with reassembly, smp/smp.c, grp/os_mgmt,
// grp/img_mgmt img_mgmt.c and img_mgmt_state.c, grp/zephyr_basic), the NCS sample Kconfig
// omi.conf enables (samples/common/mcumgr_bt_ota_dfu: characteristic RW without security,
// reassembly, a 2475-byte buffer, storage erase), omi.conf's
// CONFIG_MCUMGR_GRP_IMG_ALLOW_ERASE_PENDING, and sysbuild.conf's MCUboot in overwrite-only
// mode with downgrade prevention (CONFIG_BOOT_UPGRADE_ONLY, CONFIG_MCUBOOT_DOWNGRADE_PREVENTION).

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/fxamacker/cbor/v2"
)

// SMP is the SMP characteristic: write without response, notify.
const SMP = "da2e7828-fbce-4e01-ae9e-261174997c48"

const (
	smpBufSize  = 2475 // MCUMGR_TRANSPORT_NETBUF_SIZE (the NCS sample's default with reassembly)
	smpBufCount = 4    // MCUMGR_TRANSPORT_NETBUF_COUNT default
	smpResetMs  = 250  // MCUMGR_GRP_OS_RESET_MS default: the reset waits for its answer to go out

	mgmtErrEInval      = 3
	mgmtErrENoEnt      = 5
	mgmtErrENotSup     = 8
	imgErrHashNotFound = 8 // IMG_MGMT_ERR_HASH_NOT_FOUND
	imageMagic         = 0x96f3b83d
	tlvInfoMagic       = 0x6907
	tlvProtMagic       = 0x6908
	tlvSHA256          = 0x10
	mcubootHdrBytes    = 32
)

// mcuImage is an MCUboot image in a slot, as img_mgmt_read_info reads it.
type mcuImage struct {
	data    []byte
	version [4]uint32 // major, minor, revision, build
	hash    []byte    // the SHA-256 TLV
}

func (m *mcuImage) versionString() string {
	s := fmt.Sprintf("%d.%d.%d", m.version[0], m.version[1], m.version[2])
	if m.version[3] != 0 {
		s += fmt.Sprintf(".%d", m.version[3])
	}
	return s
}

// readImage parses an MCUboot image; nil when the bytes are not one (the slot then lists nothing).
func readImage(b []byte) *mcuImage {
	if len(b) < mcubootHdrBytes || binary.LittleEndian.Uint32(b) != imageMagic {
		return nil
	}
	hdr, prot, size := int(binary.LittleEndian.Uint16(b[8:])), int(binary.LittleEndian.Uint16(b[10:])), int(binary.LittleEndian.Uint32(b[12:]))
	off := hdr + size + prot
	if off+4 > len(b) || binary.LittleEndian.Uint16(b[off:]) != tlvInfoMagic || prot > 0 && binary.LittleEndian.Uint16(b[hdr+size:]) != tlvProtMagic {
		return nil
	}
	end := min(off+int(binary.LittleEndian.Uint16(b[off+2:])), len(b))
	for p := off + 4; p+4 <= end; {
		typ, n := binary.LittleEndian.Uint16(b[p:]), int(binary.LittleEndian.Uint16(b[p+2:]))
		if typ == tlvSHA256 && n == 32 && p+4+n <= end {
			return &mcuImage{data: append([]byte{}, b...), hash: append([]byte{}, b[p+4:p+4+n]...),
				version: [4]uint32{uint32(b[20]), uint32(b[21]), uint32(binary.LittleEndian.Uint16(b[22:])), binary.LittleEndian.Uint32(b[24:])}}
		}
		p += 4 + n
	}
	return nil
}

// SignedImage builds an MCUboot image as imgtool lays one out (header, body, TLV area with the
// SHA-256 of header and body) for version and body.
func SignedImage(version string, body []byte) []byte {
	v := version
	var maj, mnr, rev, build uint32
	fmt.Sscanf(v, "%d.%d.%d.%d", &maj, &mnr, &rev, &build)
	h := make([]byte, mcubootHdrBytes)
	binary.LittleEndian.PutUint32(h, imageMagic)
	binary.LittleEndian.PutUint16(h[8:], mcubootHdrBytes)
	binary.LittleEndian.PutUint32(h[12:], uint32(len(body)))
	h[20], h[21] = byte(maj), byte(mnr)
	binary.LittleEndian.PutUint16(h[22:], uint16(rev))
	binary.LittleEndian.PutUint32(h[24:], build)
	img := append(h, body...)
	sum := sha256.Sum256(img)
	img = binary.LittleEndian.AppendUint16(img, tlvInfoMagic)
	img = binary.LittleEndian.AppendUint16(img, 4+4+32)
	img = binary.LittleEndian.AppendUint16(img, tlvSHA256)
	img = binary.LittleEndian.AppendUint16(img, 32)
	return append(img, sum[:]...)
}

func versionLess(a, b [4]uint32) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// flash is image 0's two slots and the upload in progress (img_mgmt's g_img_mgmt_state).
type flash struct {
	primary, secondary *mcuImage
	pending, permanent bool // the secondary's next-boot state
	upBuf              []byte
	upSize             int
	upData             []byte // the secondary's bytes as uploaded
}

// stockImage is the image the simulated Omi runs at boot.
// gap: the simulator holds no image of Omi's own; it runs one built from its DIS revision and serial.
func stockImage(cfg Config) *mcuImage {
	return readImage(SignedImage(cfg.Firmware, []byte("Omi CV1 "+cfg.Firmware+" "+cfg.Serial)))
}

type smpHeader struct {
	op, flags byte
	length    uint16
	group     uint16
	seq, id   byte
}

func (h smpHeader) bytes(body []byte) []byte {
	b := []byte{h.op, h.flags, 0, 0, 0, 0, h.seq, h.id}
	binary.BigEndian.PutUint16(b[2:], uint16(len(body)))
	binary.BigEndian.PutUint16(b[4:], h.group)
	return append(b, body...)
}

// smpWriteLocked takes one ATT write command on the SMP characteristic, reassembles packets
// by their header's length, and returns the notifications to send and what to do after.
func (d *Device) smpWriteLocked(value []byte) (note string, out [][]byte, after func(), err error) {
	if len(value) > d.mtu-attHeader {
		return "", nil, nil, errors.New(ErrInvalidLength)
	}
	d.smpBuf = append(d.smpBuf, value...)
	if len(d.smpBuf) < 8 {
		return "smp fragment", nil, nil, nil
	}
	total := 8 + int(binary.BigEndian.Uint16(d.smpBuf[2:]))
	if total > smpBufSize {
		d.smpBuf = nil
		return "smp packet longer than the reassembly buffer, dropped", nil, nil, nil
	}
	if len(d.smpBuf) < total {
		return "smp fragment", nil, nil, nil
	}
	pkt := d.smpBuf[:total]
	d.smpBuf = append([]byte{}, d.smpBuf[total:]...)
	h := smpHeader{op: pkt[0], flags: pkt[1], group: binary.BigEndian.Uint16(pkt[4:]), seq: pkt[6], id: pkt[7]}
	var req map[string]any
	if err := cbor.Unmarshal(pkt[8:], &req); err != nil {
		req = nil
	}
	note, rsp, after := d.smpHandleLocked(h, req)
	body, _ := cbor.Marshal(rsp)
	rh := h
	rh.op = h.op&^7 | (h.op&7 + 1)
	whole := rh.bytes(body)
	// The response goes out in notifications of MTU - 3 (smp_bt.c).
	for o := 0; o < len(whole); o += d.mtu - attHeader {
		out = append(out, whole[o:min(o+d.mtu-attHeader, len(whole))])
	}
	return note, out, after, nil
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case uint64:
		return int(x), true
	case int64:
		return int(x), true
	}
	return 0, false
}

func (d *Device) imageListLocked() map[string]any {
	slot := func(n int, m *mcuImage, pending, confirmed, active, permanent bool) map[string]any {
		return map[string]any{"image": 0, "slot": n, "version": m.versionString(), "hash": m.hash,
			"bootable": true, "pending": pending, "confirmed": confirmed, "active": active, "permanent": permanent}
	}
	images := []any{slot(0, d.flash.primary, false, true, true, false)}
	if s := d.flash.secondary; s != nil {
		images = append(images, slot(1, s, d.flash.pending, false, false, d.flash.permanent))
	}
	return map[string]any{"images": images, "splitStatus": 0}
}

func (d *Device) smpHandleLocked(h smpHeader, req map[string]any) (string, map[string]any, func()) {
	op := h.op & 7
	switch {
	case h.group == 0 && h.id == 6 && op == 0:
		return "smp params", map[string]any{"buf_size": smpBufSize, "buf_count": smpBufCount}, nil
	case h.group == 1 && h.id == 0 && op == 0:
		return "smp image list", d.imageListLocked(), nil
	case h.group == 1 && h.id == 0 && op == 2:
		hash, _ := req["hash"].([]byte)
		confirm, _ := req["confirm"].(bool)
		switch {
		case d.flash.secondary != nil && bytes.Equal(hash, d.flash.secondary.hash):
			d.flash.pending, d.flash.permanent = true, confirm
		case bytes.Equal(hash, d.flash.primary.hash) || hash == nil && confirm:
		default:
			// SMP version 2 carries the group's own error; the original protocol, its translation.
			if h.op>>3 == 1 {
				return "smp image state: no such hash", map[string]any{"err": map[string]any{"group": 1, "rc": imgErrHashNotFound}}, nil
			}
			return "smp image state: no such hash", map[string]any{"rc": mgmtErrENoEnt}, nil
		}
		return fmt.Sprintf("smp image %s %s", map[bool]string{true: "confirm", false: "test"}[confirm], hex.EncodeToString(hash)), d.imageListLocked(), nil
	case h.group == 1 && h.id == 1 && op == 2:
		return d.uploadLocked(req)
	case h.group == 63 && h.id == 0 && op == 2:
		return "smp storage erase", map[string]any{}, nil
	case h.group == 0 && h.id == 5 && op == 2:
		return "smp os reset", map[string]any{}, func() {
			time.Sleep(smpResetMs * time.Millisecond)
			d.reboot()
		}
	}
	return fmt.Sprintf("smp group %d id %d op %d not supported", h.group, h.id, op), map[string]any{"rc": mgmtErrENotSup}, nil
}

// uploadLocked is img_mgmt_upload for image 0's secondary slot.
func (d *Device) uploadLocked(req map[string]any) (string, map[string]any, func()) {
	data, _ := req["data"].([]byte)
	off, okOff := asInt(req["off"])
	if image, ok := asInt(req["image"]); ok && image != 0 {
		return "smp upload to an image this simulator does not hold", map[string]any{"rc": mgmtErrENotSup}, nil
	}
	if !okOff || data == nil {
		return "smp upload malformed", map[string]any{"rc": mgmtErrEInval}, nil
	}
	f := &d.flash
	if off == 0 {
		size, ok := asInt(req["len"])
		if !ok {
			return "smp upload without len", map[string]any{"rc": mgmtErrEInval}, nil
		}
		// CONFIG_MCUMGR_GRP_IMG_ALLOW_ERASE_PENDING=y: a new upload erases a pending secondary.
		f.secondary, f.pending, f.permanent, f.upBuf, f.upSize = nil, false, false, nil, size
	}
	if off != len(f.upBuf) || f.upSize == 0 {
		// A request at another offset is answered with the offset the device holds.
		return fmt.Sprintf("smp upload off %d refused, at %d", off, len(f.upBuf)), map[string]any{"off": len(f.upBuf)}, nil
	}
	f.upBuf = append(f.upBuf, data...)
	if len(f.upBuf) >= f.upSize {
		f.upData, f.upBuf = f.upBuf[:f.upSize], f.upBuf[:f.upSize]
		f.secondary = readImage(f.upData)
	}
	return fmt.Sprintf("smp upload off %d len %d", off, len(data)), map[string]any{"off": len(f.upBuf)}, nil
}

// reboot is the reset: the link drops, MCUboot runs (overwrite-only: a pending secondary
// replaces the primary, unless its version is lower, which downgrade prevention erases), the
// firmware boots with its counters at their start and its storage as it was, and advertises
// again; the phone's open ask links at once.
func (d *Device) reboot() {
	d.mu.Lock()
	s := d.phone
	was := d.connectedLocked()
	if was {
		d.onDisconnectLocked()
	}
	f := &d.flash
	if f.secondary != nil && f.pending {
		if !versionLess(f.secondary.version, f.primary.version) {
			f.primary = f.secondary
			v := f.primary.version
			d.cfg.Firmware = fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) // omi.conf stamps DIS and MCUboot alike
		}
		f.secondary, f.pending, f.permanent = nil, false, false
	}
	d.boot, d.packetNext = time.Now(), d.cfg.PacketStart
	now := d.connectedLocked()
	if now {
		d.onConnectLocked()
	}
	d.mu.Unlock()
	if was {
		emit(s, Event{Op: "disconnected"})
	}
	if now {
		emit(s, Event{Op: "connected"})
	}
}

// Running is the hash of the image the device runs (hex).
func (d *Device) Running() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return hex.EncodeToString(d.flash.primary.hash)
}
