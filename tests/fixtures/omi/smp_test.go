package omi

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
)

// textMaps decodes nested maps with text keys as map[string]any.
var textMaps, _ = cbor.DecOptions{DefaultMapType: reflect.TypeOf(map[string]any(nil))}.DecMode()

// smpClient sends SMP requests as ATT write commands of MTU - 3 and merges the responses.
type smpClient struct {
	t   *testing.T
	d   *Device
	ev  <-chan Event
	seq byte
}

func (c *smpClient) do(op byte, group uint16, id byte, body map[string]any) map[string]any {
	c.t.Helper()
	c.seq++
	p, _ := cbor.Marshal(body)
	pkt := smpHeader{op: op, group: group, seq: c.seq, id: id}.bytes(p)
	step := c.d.State().MTU - attHeader
	for o := 0; o < len(pkt); o += step {
		if err := c.d.WriteCommand(SMP, pkt[o:min(o+step, len(pkt))]); err != nil {
			c.t.Fatal(err)
		}
	}
	var got []byte
	for {
		select {
		case e := <-c.ev:
			if e.Op != "notify" || e.Char != SMP {
				continue
			}
			got = append(got, e.Value...)
			if len(got) >= 8 && len(got) == 8+int(binary.BigEndian.Uint16(got[2:])) {
				if got[0]&7 != op+1 || got[6] != c.seq {
					c.t.Fatalf("response %x to request op %d seq %d", got[:8], op, c.seq)
				}
				var m map[string]any
				if err := textMaps.Unmarshal(got[8:], &m); err != nil {
					c.t.Fatal(err)
				}
				return m
			}
		case <-time.After(5 * time.Second):
			c.t.Fatal("no SMP response")
		}
	}
}

func linked(t *testing.T) (*Device, <-chan Event) {
	d, err := New(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	in, err := d.Attach()
	if err != nil {
		t.Fatal(err)
	}
	// The phone drains what the device sends, as the WebSocket does.
	ev := make(chan Event, 1024)
	go func() {
		for e := range in {
			ev <- e
		}
	}()
	t.Cleanup(d.Detach)
	if e := <-ev; e.Op != "connected" {
		t.Fatal(e)
	}
	d.SetMTU(DeviceMaxMTU)
	if err := d.Subscribe(SMP); err != nil {
		t.Fatal(err)
	}
	return d, ev
}

// An image uploaded over SMP in reassembled packets, confirmed and reset into, is what the
// device runs after the restart; the phone's link drops and comes back.
func TestSMPUpdateRunsTheUploadedImage(t *testing.T) {
	d, ev := linked(t)
	c := &smpClient{t: t, d: d, ev: ev}
	if err := d.Write(SMP, []byte{0}); err == nil {
		t.Fatal("the SMP characteristic took a write request")
	}
	if m := c.do(0, 0, 6, map[string]any{}); m["buf_size"] != uint64(smpBufSize) {
		t.Fatalf("params: %v", m)
	}
	before := c.do(0, 1, 0, nil)["images"].([]any)
	if len(before) != 1 || !before[0].(map[string]any)["active"].(bool) {
		t.Fatalf("image list before: %v", before)
	}
	img := SignedImage(d.State().Firmware, bytes.Repeat([]byte{7}, 5000))
	want := readImage(img).hash
	for off := 0; off < len(img); {
		n := min(2000, len(img)-off)
		req := map[string]any{"data": img[off : off+n], "off": off}
		if off == 0 {
			req["len"] = len(img)
		}
		m := c.do(2, 1, 1, req)
		next, _ := asInt(m["off"])
		if next != off+n {
			t.Fatalf("upload at %d: %v", off, m)
		}
		off = next
	}
	list := c.do(2, 1, 0, map[string]any{"hash": want, "confirm": true})["images"].([]any)
	if s := list[1].(map[string]any); !s["permanent"].(bool) || !bytes.Equal(s["hash"].([]byte), want) {
		t.Fatalf("confirmed slot: %v", s)
	}
	if m := c.do(2, 63, 0, nil); len(m) != 0 {
		t.Fatalf("storage erase: %v", m)
	}
	c.do(2, 0, 5, nil)
	for _, op := range []string{"disconnected", "connected"} {
		select {
		case e := <-ev:
			if e.Op != op {
				t.Fatalf("after the reset: %v, want %s", e, op)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no %s after the reset", op)
		}
	}
	if got := d.State().Running; got != hex.EncodeToString(want) {
		t.Fatalf("running %s, want %x", got, want)
	}
}

// MCUboot's downgrade prevention erases a lower version instead of booting it.
func TestSMPDowngradeIsNotBooted(t *testing.T) {
	d, ev := linked(t)
	c := &smpClient{t: t, d: d, ev: ev}
	was := d.State().Running
	img := SignedImage("3.0.23", []byte{1, 2, 3})
	c.do(2, 1, 1, map[string]any{"data": img, "off": 0, "len": len(img)})
	c.do(2, 1, 0, map[string]any{"hash": readImage(img).hash, "confirm": true})
	c.do(2, 0, 5, nil)
	<-ev
	<-ev
	if d.State().Running != was || d.State().Firmware != DefaultConfig().Firmware {
		t.Fatalf("a lower version booted: %+v", d.State())
	}
}

// The release package the simulator is updated with holds one image of Omi's own release
// size, which MCUboot reads as an image of the simulator's revision. The size is the
// release's as measured (omi.signed.bin in Omi_CV1_OTA_v3.0.26.zip, sha256 57428891…d64c7,
// 2026-12-08), held here apart from ImageBytes so that lowering the constant is red; past
// 65,535 bytes, so the upload's offsets take CBOR's four-byte integers (RFC 8949 §3.1,
// additional information 26) and its data two-byte lengths, which n.firmware D12 misorders.
func TestPackageImageIsReleaseSize(t *testing.T) {
	const release = 269100
	if ImageBytes != release || ImageBytes <= 0xFFFF {
		t.Fatalf("ImageBytes is %d, the release's image %d bytes", ImageBytes, release)
	}
	base, err := Package(t.TempDir(), Config{Firmware: "3.0.26", Serial: "s"})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(base + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("omi.signed.bin")
	if err != nil {
		t.Fatal(err)
	}
	img, _ := io.ReadAll(f)
	m := readImage(img)
	if len(img) != ImageBytes || m == nil || m.versionString() != "3.0.26" {
		t.Fatalf("the package's image is %d bytes (want %d), an MCUboot image of 3.0.26: %v", len(img), ImageBytes, m != nil && m.versionString() == "3.0.26")
	}
}
