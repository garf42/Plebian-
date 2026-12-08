package omi

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"plebian/tests/fixtures/speech"
)

var script = []speech.Line{
	{Speaker: "a", Text: "so about that gravel delivery I can bring it wednesday", PauseMs: 800},
	{Speaker: "b", Text: "fifteen yards should do it", PauseMs: 0},
}

func frames(t *testing.T, c speech.Codec) [][]byte {
	t.Helper()
	f, _, err := speech.Frames(script, c)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// phone collects everything the device sends.
type phone struct {
	mu  sync.Mutex
	evs []Event
}

func attach(t *testing.T, d *Device) *phone {
	t.Helper()
	ch, err := d.Attach()
	if err != nil {
		t.Fatal(err)
	}
	p := &phone{}
	go func() {
		for ev := range ch {
			p.mu.Lock()
			p.evs = append(p.evs, ev)
			p.mu.Unlock()
		}
	}()
	p.wait(t, func(evs []Event) bool { return len(evs) > 0 && evs[0].Op == "connected" })
	return p
}

func (p *phone) wait(t *testing.T, done func([]Event) bool) []Event {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		p.mu.Lock()
		evs := append([]Event{}, p.evs...)
		p.mu.Unlock()
		if done(evs) {
			return evs
		}
	}
	t.Fatal("timed out waiting for the device")
	return nil
}

// on returns the notification values on char from index from.
func on(evs []Event, char string, from int) [][]byte {
	var out [][]byte
	for _, e := range evs[min(from, len(evs)):] {
		if e.Op == "notify" && e.Char == char {
			out = append(out, e.Value)
		}
	}
	return out
}

func device(t *testing.T, fw string, c speech.Codec, packetStart uint16) *Device {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Firmware, cfg.Codec, cfg.PacketStart, cfg.FrameInterval = fw, c, packetStart, 0
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The notifications reassemble into exactly the frames the speech generator
// made, across a wrap of the u16 packet number, at the smallest MTU the
// firmware streams at (fragmenting) and at its largest (one frame each).
func TestAudioReassemblesAcrossWrapAndMTUs(t *testing.T) {
	for _, c := range []speech.Codec{speech.Codec21, speech.Codec20} {
		want := frames(t, c)
		for _, mtu := range []int{MinimalPacketSize, DeviceMaxMTU} {
			d := device(t, "3.0.24", c, 0xFFFF-10)
			p := attach(t, d)
			if got := d.SetMTU(517); got != DeviceMaxMTU {
				t.Fatalf("MTU exchange gave %d", got)
			}
			d.SetMTU(mtu)
			must(t, d.Subscribe(AudioData))
			d.Talk(want)
			per, count := mtu-attHeader-fragmentHeader, 0
			for _, f := range want {
				count += (len(f) + per - 1) / per
			}
			notes := on(p.wait(t, func(evs []Event) bool { return len(on(evs, AudioData, 0)) == count }), AudioData, 0)
			var a Assembler
			wrapped, split := false, false
			for i, n := range notes {
				a.Add(n)
				if i > 0 && binary.LittleEndian.Uint16(n) == 0 && binary.LittleEndian.Uint16(notes[i-1]) == 0xFFFF {
					wrapped = true
				}
				if len(n) > mtu-attHeader {
					t.Fatalf("notification of %d bytes over MTU %d", len(n), mtu)
				}
				split = split || n[2] > 0
			}
			got := a.Frames()
			if len(got) != len(want) {
				t.Fatalf("codec %d MTU %d: %d frames back, want %d", c.ID, mtu, len(got), len(want))
			}
			for i := range want {
				if !bytes.Equal(got[i].Data, want[i]) {
					t.Fatalf("codec %d MTU %d: frame %d differs", c.ID, mtu, i)
				}
			}
			if !wrapped {
				t.Fatalf("codec %d MTU %d: packet numbers never wrapped", c.ID, mtu)
			}
			maxFrame := 0
			for _, f := range want {
				maxFrame = max(maxFrame, len(f))
			}
			if wantSplit := maxFrame > mtu-attHeader-fragmentHeader; split != wantSplit {
				t.Fatalf("codec %d MTU %d: fragmented=%v, want %v", c.ID, mtu, split, wantSplit)
			}
			if st := d.Storage().(map[string]any); st["write_seq"].(uint64) != 0 {
				t.Fatalf("live audio also went to storage: %v", st["write_seq"])
			}
		}
	}
}

func TestBelowMinimalMTUAudioGoesToStorage(t *testing.T) {
	d := device(t, "3.0.24", speech.Codec21, 0)
	p := attach(t, d)
	must(t, d.Subscribe(AudioData)) // MTU stays at the ATT default, 23
	d.Talk(frames(t, speech.Codec21))
	if n := on(p.wait(t, func([]Event) bool { return true }), AudioData, 0); len(n) != 0 {
		t.Fatalf("%d audio notifications at MTU 23", len(n))
	}
	if st := d.Storage().(map[string]any); st["write_seq"].(uint64) == 0 {
		t.Fatal("nothing stored")
	}
}

// A double tap with no audio streaming is the pinned firmware's 12 bytes (button.c send_tap):
// the words (2, 0) and a marker of 0, sent at once.
func TestButtonHapticTimeSync(t *testing.T) {
	d := device(t, "3.0.26", speech.Codec21, 0)
	p := attach(t, d)
	must(t, d.Subscribe(Button))
	if !d.DoubleTap() {
		t.Fatal("tap not heard")
	}
	evs := p.wait(t, func(evs []Event) bool { return len(on(evs, Button, 0)) == 1 })
	if v := on(evs, Button, 0)[0]; !bytes.Equal(v, []byte{DoubleTap, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("button value %v, want the pin's 12 bytes, marker 0", v)
	}
	for _, level := range []byte{1, 2, 3} {
		must(t, d.Write(Haptic, []byte{level}))
	}
	sync := uint32(1764000000)
	must(t, d.Write(TimeSyncWrite, binary.LittleEndian.AppendUint32(nil, sync)))
	if err := d.Write(TimeSyncWrite, []byte{1, 2, 3}); err == nil || err.Error() != ErrInvalidLength {
		t.Fatalf("3-byte time sync: %v", err)
	}
	if err := d.Write(Button, []byte{1}); err == nil || err.Error() != ErrWriteNotPermitted {
		t.Fatalf("write to button: %v", err)
	}
	var notes []string
	for _, w := range d.Writes() {
		notes = append(notes, w.Note)
	}
	if got := strings.Join(notes[:4], "|"); got != "haptic 100 ms|haptic 300 ms|haptic 500 ms|time sync 1764000000" {
		t.Fatalf("writes %q", got)
	}
	v, err := d.Read(TimeSyncRead)
	if got := binary.LittleEndian.Uint32(v); err != nil || got < sync || got > sync+1 {
		t.Fatalf("device time %d", got)
	}
	if fw, _ := d.Read(FirmwareRev); string(fw) != "3.0.26" {
		t.Fatalf("firmware %q", fw)
	}
	d.SetRange(false)
	p.wait(t, func(evs []Event) bool { return evs[len(evs)-1].Op == "disconnected" })
	if d.DoubleTap() {
		t.Fatal("a tap out of range reached the phone")
	}
}

// The pin's bootloader identity as its firmware serves it (Omi_CV1_v3.0.26 docs/gatt-map.md
// "Installed bootloader identity", boot_identity.c): by default measured, the release build's
// loader (cv1-bootloader-policy.json build_boot_sha256); a config gives another loader, another
// status or none; read only. The release package's JSON names the policy's approved loaders in
// its order, as firmware/build.sh writes them.
func TestBootloaderIdentity(t *testing.T) {
	const release = "6cfd4a70a715c8885dd86db96eb97286590852dd4b0f28d9f7374faad235cad1"
	head, _ := hex.DecodeString("010101000000000000000100") // schema 1, measured, SHA-256, 0, start 0, length 65536 LE
	for _, c := range []struct {
		name string
		boot []byte
		want []byte // nil: no such characteristic
	}{
		{"default", DefaultConfig().Boot, append(head, must32(t, release)...)},
		{"unapproved", BootIdentityValue(BootMeasured, strings.Repeat("ab", 32)), append(append([]byte{}, head...), bytes.Repeat([]byte{0xab}, 32)...)},
		{"not ready", BootIdentityValue(BootNotReady, release), append([]byte{1, 4}, append(head[2:], make([]byte, 32)...)...)},
		{"none", nil, nil},
	} {
		cfg := DefaultConfig()
		cfg.Boot = c.boot
		d, err := New(cfg)
		must(t, err)
		attach(t, d)
		v, err := d.Read(BootIdentity)
		if c.want == nil {
			if err == nil || err.Error() != ErrNotFound {
				t.Fatalf("%s: read %x, %v; want %s", c.name, v, err, ErrNotFound)
			}
			continue
		}
		if err != nil || !bytes.Equal(v, c.want) {
			t.Fatalf("%s: read %x, %v; want the pin's 44 bytes %x", c.name, v, err, c.want)
		}
		if err := d.Write(BootIdentity, []byte{1}); err == nil || err.Error() != ErrWriteNotPermitted {
			t.Fatalf("%s: write to the bootloader identity: %v", c.name, err)
		}
	}
	base, err := Package(t.TempDir(), DefaultConfig())
	must(t, err)
	raw, err := os.ReadFile(base + ".json")
	must(t, err)
	var meta struct {
		Bootloaders []string `json:"bootloaders"`
	}
	must(t, json.Unmarshal(raw, &meta))
	if want := []string{release, "c80cf2fd68b67328c9c7692391a21f87630b266698c2ae9e251967f3e43da086"}; strings.Join(meta.Bootloaders, " ") != strings.Join(want, " ") {
		t.Fatalf("the package's bootloaders %q, want the policy's approved_boot_sha256 %q", meta.Bootloaders, want)
	}
}

// The simulator's loaders are the pin's policy's: ApprovedBootSHA256 its approved_boot_sha256
// in its order, BuildBootSHA256 its build_boot_sha256, read from the byte copy of the tag's
// omi/firmware/bootloader/cv1-bootloader-policy.json that firmware/build.sh compares with the
// tag, so a pin moving the policy turns this red until the simulator follows.
func TestBootDigestsAreThePinsPolicy(t *testing.T) {
	raw, err := os.ReadFile("../../firmware/omi/cv1-bootloader-policy.json")
	must(t, err)
	var policy struct {
		Approved []string `json:"approved_boot_sha256"`
		Build    string   `json:"build_boot_sha256"`
	}
	must(t, json.Unmarshal(raw, &policy))
	if strings.Join(ApprovedBootSHA256, " ") != strings.Join(policy.Approved, " ") || BuildBootSHA256 != policy.Build {
		t.Fatalf("the simulator's loaders: approved %q, build %s; the pin's policy: approved_boot_sha256 %q, build_boot_sha256 %s",
			ApprovedBootSHA256, BuildBootSHA256, policy.Approved, policy.Build)
	}
}

func must32(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		t.Fatalf("%q is not a SHA-256", s)
	}
	return b
}

// While audio streams, a double tap waits for the frame being captured and follows its last
// fragment, marked 0x10000 | that fragment's packet number (button.c button_audio_frame,
// end_checkpoint.h end_checkpoint_marker), across the u16 wrap.
func TestDoubleTapFollowsItsFrame(t *testing.T) {
	d := device(t, "3.0.26", speech.Codec21, 0xFFFF-2)
	d.cfg.FrameInterval = time.Duration(speech.Codec21.FrameMs()) * time.Millisecond
	p := attach(t, d)
	d.SetMTU(MinimalPacketSize)
	must(t, d.Subscribe(AudioData))
	must(t, d.Subscribe(Button))
	talked := make(chan struct{})
	go func() { d.Talk(frames(t, speech.Codec21)[:50]); close(talked) }()
	p.wait(t, func(evs []Event) bool { return len(on(evs, AudioData, 0)) >= 3 })
	if !d.DoubleTap() {
		t.Fatal("tap not heard")
	}
	<-talked
	evs := p.wait(t, func(evs []Event) bool { return len(on(evs, Button, 0)) == 1 })
	i := 0
	for evs[i].Char != Button {
		i++
	}
	v, before := evs[i].Value, evs[i-1]
	if len(v) != 12 || !bytes.Equal(v[:8], []byte{DoubleTap, 0, 0, 0, 0, 0, 0, 0}) || before.Char != AudioData ||
		binary.LittleEndian.Uint32(v[8:]) != 0x10000|uint32(binary.LittleEndian.Uint16(before.Value)) {
		t.Fatalf("the tap %v after %s %v: want 12 bytes, (2, 0) and 0x10000 | the packet number of the audio notification before it", v, before.Char, before.Value[:min(3, len(before.Value))])
	}
	if next := on(evs, AudioData, i+1); len(next) > 0 && next[0][2] != 0 {
		t.Fatalf("the tap came inside a frame: the next fragment's index is %d", next[0][2])
	}
}

// A double tap waiting for its frame is lost with its link (button.c: each pending tap keeps
// its own connection, send_tap notifies only that one and does not retry a dead one,
// button_audio_frame marks 0 unless the frame went on the tap's connection): nothing reaches
// the phone after the link drops, nor on a link that comes back while the talk goes on.
func TestDoubleTapLostWithItsLink(t *testing.T) {
	for _, relink := range []bool{false, true} {
		t.Run(map[bool]string{false: "dropped", true: "relinked"}[relink], func(t *testing.T) { tapLostWithItsLink(t, relink) })
	}
}

func tapLostWithItsLink(t *testing.T, relink bool) {
	d := device(t, "3.0.26", speech.Codec21, 0)
	// A frame interval long enough that the link drops well before the frame the tap waits for.
	d.cfg.FrameInterval = 300 * time.Millisecond
	p := attach(t, d)
	subscribe := func() {
		d.SetMTU(MinimalPacketSize)
		must(t, d.Subscribe(AudioData))
		must(t, d.Subscribe(Button))
	}
	subscribe()
	talked := make(chan struct{})
	go func() { d.Talk(frames(t, speech.Codec21)[:4]); close(talked) }()
	p.wait(t, func(evs []Event) bool { return len(on(evs, AudioData, 0)) >= 1 })
	if !d.DoubleTap() {
		t.Fatal("tap not heard")
	}
	d.SetRange(false)
	if relink {
		d.SetRange(true)
		subscribe()
	}
	<-talked
	evs := p.wait(t, func(evs []Event) bool {
		n := 0
		for _, e := range evs {
			if e.Op == "disconnected" || e.Op == "connected" {
				n++
			}
		}
		return relink && n == 3 || !relink && n == 2
	})
	if b := on(evs, Button, 0); len(b) != 0 {
		t.Fatalf("a tap queued behind a frame reached the phone after its link dropped: %x", b)
	}
}

// Offline audio lands in ring records stamped by the device clock and syncs
// back byte for byte over the 3.0.20+ ring protocol.
func TestRingOfflineSync(t *testing.T) {
	want := frames(t, speech.Codec21)
	d := device(t, "3.0.24", speech.Codec21, 0)
	p := attach(t, d)
	sync := uint32(1764000000)
	must(t, d.Write(TimeSyncWrite, binary.LittleEndian.AppendUint32(nil, sync)))
	d.SetRange(false)
	d.Talk(want)
	d.SetRange(true)
	d.SetMTU(DeviceMaxMTU)
	must(t, d.Subscribe(StorageData))
	status, _ := d.Read(StorageRead)
	n := binary.LittleEndian.Uint32(status[4:])
	if n == 0 || binary.LittleEndian.Uint32(status[0:]) != n*recordBytes || binary.LittleEndian.Uint32(status[12:]) != 1 {
		t.Fatalf("status %v", status)
	}
	mark := len(p.wait(t, func([]Event) bool { return true }))
	must(t, d.Write(StorageData, []byte{0x10}))
	evs := p.wait(t, func(evs []Event) bool { return len(on(evs, StorageData, mark)) == 1 })
	info := on(evs, StorageData, mark)[0]
	if len(info) != 41 || info[0] != ntInfo || be64(info[9:]) != uint64(n) || binary.BigEndian.Uint16(info[29:]) != recordBytes {
		t.Fatalf("info %v", info)
	}
	ringID := be64(info[33:])
	mark = len(evs)
	must(t, d.Write(StorageData, binary.BigEndian.AppendUint64([]byte{0x11}, 0)))
	evs = p.wait(t, func(evs []Event) bool {
		ns := on(evs, StorageData, mark)
		return len(ns) > 0 && ns[len(ns)-1][0] == ntDone
	})
	ns := on(evs, StorageData, mark)
	if ns[0][0] != ntReadBegin || binary.BigEndian.Uint32(ns[0][9:]) != n {
		t.Fatalf("read begin %v", ns[0])
	}
	var raw []byte
	for _, x := range ns[1 : len(ns)-1] {
		if x[0] != ntData || len(x) > DeviceMaxMTU-attHeader {
			t.Fatalf("data note %d bytes", len(x))
		}
		raw = append(raw, x[1:]...)
	}
	if done := ns[len(ns)-1]; done[1] != stOK || be64(done[2:]) != uint64(n) || len(raw) != int(n)*recordBytes {
		t.Fatalf("done %v with %d bytes", done, len(raw))
	}
	var got [][]byte
	for off := 0; off < len(raw); off += recordBytes {
		ts := binary.BigEndian.Uint32(raw[off:])
		if ts&tsUptimeFlag != 0 || ts < sync || ts > sync+5 {
			t.Fatalf("record timestamp %d", ts)
		}
		got = append(got, Unpack(raw[off+4:off+recordBytes])...)
	}
	if len(got) != len(want) {
		t.Fatalf("%d frames back, want %d", len(got), len(want))
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("frame %d differs", i)
		}
	}
	mark = len(evs)
	must(t, d.Write(StorageData, binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64([]byte{0x15}, ringID+1), uint64(n))))
	must(t, d.Write(StorageData, binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint64([]byte{0x15}, ringID), uint64(n))))
	evs = p.wait(t, func(evs []Event) bool { return len(on(evs, StorageData, mark)) == 2 })
	if acks := on(evs, StorageData, mark); acks[0][1] != stIDMismatch || acks[1][1] != stOK {
		t.Fatalf("advance acks %v", acks)
	}
	if status, _ = d.Read(StorageRead); binary.LittleEndian.Uint32(status[4:]) != 0 {
		t.Fatalf("unread after advance: %v", status)
	}
}

func TestMultiFileAndLengthListProtocols(t *testing.T) {
	want := frames(t, speech.Codec21)
	check := func(t *testing.T, got [][]byte) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%d frames back, want %d", len(got), len(want))
		}
		for i := range want {
			if !bytes.Equal(got[i], want[i]) {
				t.Fatalf("frame %d differs", i)
			}
		}
	}
	offline := func(t *testing.T, fw string) (*Device, *phone) {
		d := device(t, fw, speech.Codec21, 0)
		p := attach(t, d)
		must(t, d.Write(TimeSyncWrite, binary.LittleEndian.AppendUint32(nil, 1764000000)))
		d.SetRange(false)
		d.Talk(want)
		d.SetRange(true)
		d.SetMTU(DeviceMaxMTU)
		must(t, d.Subscribe(StorageData))
		return d, p
	}
	ends := func(b byte) func([]Event) bool {
		return func(evs []Event) bool { ns := on(evs, StorageData, 0); return len(ns) > 0 && ns[len(ns)-1][0] == b }
	}

	t.Run("3.0.18 multi-file", func(t *testing.T) {
		d, p := offline(t, "3.0.18")
		status, _ := d.Read(StorageRead)
		if binary.LittleEndian.Uint32(status[4:]) != 1 {
			t.Fatalf("status %v", status)
		}
		must(t, d.Write(StorageData, []byte{0x10}))
		list := on(p.wait(t, func(evs []Event) bool { return len(on(evs, StorageData, 0)) == 1 }), StorageData, 0)[0]
		if list[0] != 1 || binary.BigEndian.Uint32(list[1:]) < 1764000000 || binary.BigEndian.Uint32(list[5:]) != binary.LittleEndian.Uint32(status) {
			t.Fatalf("list %v", list)
		}
		must(t, d.Write(StorageData, []byte{0x11, 0, 0, 0, 0, 0}))
		ns := on(p.wait(t, ends(100)), StorageData, 0) // the list, [0], the records, [100]
		if ns[1][0] != 0 {
			t.Fatalf("read not acknowledged: %v", ns[1])
		}
		var got [][]byte
		for _, x := range ns[2 : len(ns)-1] {
			if len(x) != recordBytes || binary.BigEndian.Uint32(x) < 1764000000 {
				t.Fatalf("record of %d bytes", len(x))
			}
			got = append(got, Unpack(x[4:])...)
		}
		check(t, got)
		must(t, d.Write(StorageData, []byte{0x12, 0}))
		p.wait(t, func(evs []Event) bool {
			ns := on(evs, StorageData, 0)
			return ns[len(ns)-1][0] == 0 && len(ns[len(ns)-1]) == 1
		})
		if status, _ = d.Read(StorageRead); binary.LittleEndian.Uint32(status[4:]) != 0 {
			t.Fatalf("files after delete: %v", status)
		}
	})
	t.Run("3.0.16 length list", func(t *testing.T) {
		d, p := offline(t, "3.0.16")
		status, _ := d.Read(StorageRead)
		total := binary.LittleEndian.Uint32(status)
		if total == 0 || total%recordAudio != 0 || binary.LittleEndian.Uint32(status[8:]) < 1764000000 {
			t.Fatalf("status %v", status)
		}
		must(t, d.Write(StorageData, []byte{0x00, 1, 0, 0, 0, 0}))
		ns := on(p.wait(t, ends(100)), StorageData, 0)
		var got [][]byte
		for _, x := range ns[:len(ns)-1] {
			if len(x) != recordAudio {
				t.Fatalf("block of %d bytes", len(x))
			}
			got = append(got, Unpack(x)...)
		}
		check(t, got)
		if ns[0][0] != 0xFF || binary.LittleEndian.Uint32(ns[0][1:]) < 1764000000 {
			t.Fatalf("no timestamp marker opening the recording: %v", ns[0][:5])
		}
		must(t, d.Write(StorageData, []byte{0x01, 1, 0, 0, 0, 0}))
		if status, _ = d.Read(StorageRead); binary.LittleEndian.Uint32(status) != 0 {
			t.Fatal("stream not cleared")
		}
	})
}

// wsDial is a minimal RFC 6455 client: it reads the server's text frames.
func wsDial(t *testing.T, addr string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	must(t, err)
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	_, err = io.WriteString(conn, "GET /phone/events HTTP/1.1\r\nHost: "+addr+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: "+base64.StdEncoding.EncodeToString(key)+"\r\n\r\n")
	must(t, err)
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 101 {
		t.Fatalf("upgrade: %v %v", err, resp)
	}
	return conn, br
}

func wsEvent(t *testing.T, br *bufio.Reader) Event {
	t.Helper()
	var h [2]byte
	_, err := io.ReadFull(br, h[:])
	must(t, err)
	n := int(h[1] & 0x7F)
	if n == 126 {
		var l [2]byte
		_, _ = io.ReadFull(br, l[:])
		n = int(binary.BigEndian.Uint16(l[:]))
	}
	p := make([]byte, n)
	_, err = io.ReadFull(br, p)
	must(t, err)
	var ev Event
	must(t, json.Unmarshal(p, &ev))
	return ev
}

func TestHTTPFace(t *testing.T) {
	d := device(t, "3.0.24", speech.Codec21, 0)
	srv := httptest.NewServer(Handler(d))
	defer srv.Close()
	post := func(path, body string) map[string]any {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		must(t, err)
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out
	}
	conn, br := wsDial(t, strings.TrimPrefix(srv.URL, "http://"))
	defer conn.Close()
	if ev := wsEvent(t, br); ev.Op != "connected" {
		t.Fatalf("first event %+v", ev)
	}
	if out := post("/phone/mtu", `{"mtu":517}`); out["mtu"].(float64) != DeviceMaxMTU {
		t.Fatalf("mtu %v", out)
	}
	post("/phone/subscribe", `{"char":"`+Button+`"}`)
	post("/control/double_tap", "")
	if ev := wsEvent(t, br); ev.Op != "notify" || ev.Char != Button || ev.Value[0] != DoubleTap {
		t.Fatalf("tap event %+v", ev)
	}
	post("/phone/write", `{"char":"`+Haptic+`","value":"AQ=="}`)
	out := post("/phone/read", `{"char":"`+AudioCodec+`"}`)
	if v, _ := base64.StdEncoding.DecodeString(out["value"].(string)); len(v) != 1 || v[0] != 21 {
		t.Fatalf("codec read %v", out)
	}
	if out := post("/phone/read", `{"char":"`+Haptic+`"}`); out["error"] != ErrReadNotPermitted {
		t.Fatalf("haptic read %v", out)
	}
	resp, _ := http.Get(srv.URL + "/control/writes")
	var writes []Write
	_ = json.NewDecoder(resp.Body).Decode(&writes)
	if len(writes) != 1 || writes[0].Note != "haptic 100 ms" {
		t.Fatalf("writes %+v", writes)
	}
	post("/control/range", `{"in":false}`)
	if ev := wsEvent(t, br); ev.Op != "disconnected" {
		t.Fatalf("out of range %+v", ev)
	}
	post("/control/range", `{"in":true}`)
	if ev := wsEvent(t, br); ev.Op != "connected" {
		t.Fatalf("back in range %+v", ev)
	}
	if _, err := d.Attach(); err == nil {
		t.Fatal("a second phone attached")
	}
}

// POST /control/boot sets what the bootloader identity reads, as another pendant reports it
// (an unapproved loader, status 2 unreadable, the release build's loader again); a phone reads
// it at its next link. A body no pendant could report (a status past boot_identity.h's, a
// digest with any status but measured, a measured status without a well-formed digest) is
// refused and changes nothing.
func TestHTTPBootControl(t *testing.T) {
	d := device(t, "3.0.26", speech.Codec21, 0)
	srv := httptest.NewServer(Handler(d))
	defer srv.Close()
	post := func(path, body string) (int, map[string]any) {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		must(t, err)
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	conn, br := wsDial(t, strings.TrimPrefix(srv.URL, "http://"))
	defer conn.Close()
	if ev := wsEvent(t, br); ev.Op != "connected" {
		t.Fatalf("first event %+v", ev)
	}
	read := func() []byte {
		_, out := post("/phone/read", `{"char":"`+BootIdentity+`"}`)
		v, _ := base64.StdEncoding.DecodeString(fmt.Sprint(out["value"]))
		return v
	}
	other := strings.Repeat("ab", 32)
	for _, c := range []struct {
		body string
		want []byte
	}{
		{`{"status":1,"sha256":"` + other + `"}`, BootIdentityValue(BootMeasured, other)},
		{`{"status":2}`, BootIdentityValue(BootUnreadable, "")},
		{`{"status":1,"sha256":"` + BuildBootSHA256 + `"}`, DefaultConfig().Boot},
	} {
		code, out := post("/control/boot", c.body)
		got, _ := base64.StdEncoding.DecodeString(fmt.Sprint(out["value"]))
		if code != 200 || !bytes.Equal(got, c.want) {
			t.Fatalf("POST /control/boot %s: %d %v, want 200 and %x", c.body, code, out, c.want)
		}
		post("/control/range", `{"in":false}`)
		post("/control/range", `{"in":true}`)
		if v := read(); !bytes.Equal(v, c.want) {
			t.Fatalf("after POST /control/boot %s and a re-link the phone reads %x, want %x", c.body, v, c.want)
		}
	}
	for _, body := range []string{`{}`, `{"status":5}`, `{"status":-1}`, `{"status":1}`, `{"status":2,"sha256":"` + other + `"}`,
		`{"status":1,"sha256":"` + strings.ToUpper(other) + `"}`, `{"status":1,"sha256":"` + other[:62] + `"}`, `{"status":1,"sha256":"x"}`} {
		if code, out := post("/control/boot", body); code != 400 {
			t.Fatalf("POST /control/boot %s answered %d %v, want 400", body, code, out)
		}
		if v := read(); !bytes.Equal(v, DefaultConfig().Boot) {
			t.Fatalf("a refused POST /control/boot %s changed the identity to %x", body, v)
		}
	}
}
