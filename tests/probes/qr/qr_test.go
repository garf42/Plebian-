// Probe: skip2/go-qrcode as install and `plebian pair` print the pairing link
// (server/cmd/plebian pair: qrcode.New(uri, qrcode.Medium).ToSmallString(false) on the
// terminal), read back from the printed characters, not the library's bitmap, and decoded
// by ZXing's decoder (gozxing, independent of go-qrcode). The printed characters light the
// terminal's foreground for white modules, so on a light-on-dark terminal the code reads
// dark on light. Links: the longest addresses install names (an IPv4 tailnet address on
// HTTP's 80, a loopback address on a five-digit port) with a pairing code of the length
// NewPairCode makes (128 bits, base32). Run twice per arch.
//
//	cd tests/probes/qr && go test -count=1 -v .
package qr

import (
	"crypto/rand"
	"encoding/base32"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	zqr "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/skip2/go-qrcode"
)

// fromTerminal turns ToSmallString's characters back into modules (true = light).
func fromTerminal(s string) [][]bool {
	var rows [][]bool
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		var top, bot []bool
		for _, r := range line {
			switch r {
			case '█':
				top, bot = append(top, true), append(bot, true)
			case '▀':
				top, bot = append(top, true), append(bot, false)
			case '▄':
				top, bot = append(top, false), append(bot, true)
			default:
				top, bot = append(top, false), append(bot, false)
			}
		}
		rows = append(rows, top, bot)
	}
	return rows
}

// image draws the modules at scale pixels each, light as white.
func draw(m [][]bool, scale int) image.Image {
	img := image.NewGray(image.Rect(0, 0, len(m[0])*scale, len(m)*scale))
	for y, row := range m {
		for x, light := range row {
			c := color.Gray{}
			if light {
				c.Y = 255
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetGray(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	return img
}

// modules is the library's own bitmap (with its quiet zone), light as true.
func modules(q *qrcode.QRCode) [][]bool {
	bm := q.Bitmap()
	m := make([][]bool, len(bm))
	for y := range bm {
		m[y] = make([]bool, len(bm[y]))
		for x := range bm[y] {
			m[y][x] = !bm[y][x]
		}
	}
	return m
}

// located reports whether ZXing's detector (finder patterns, as a scanner meets a code in
// a picture) finds and reads the printed code at 4 pixels a module.
func located(m [][]bool, uri string) bool {
	bmp, err := gozxing.NewBinaryBitmapFromImage(draw(m, 4))
	if err != nil {
		return false
	}
	res, err := zqr.NewQRCodeReader().Decode(bmp, nil)
	return err == nil && res.GetText() == uri
}

func newCode() string {
	b := make([]byte, 16) // NewPairCode's 128 bits
	rand.Read(b)
	return strings.TrimRight(base32.StdEncoding.EncodeToString(b), "=")
}

// The gate is what the printed characters carry: exactly the library's modules (the extra
// half row a terminal line adds is background), and those modules decode to the link.
// ZXing's detector is a different matter: it misses about 1 in 300 of these codes drawn
// pixel-perfect although each decodes from its modules (10 of 3,000, 2026-12-02), so how
// often it locates the code is measured over many codes and recorded, not gated; a phone's
// scanner is another detector, met at first run (phone.pair), and the link the same
// screen prints pairs when pasted.
func TestPairingQR(t *testing.T) {
	code := newCode()
	for _, addr := range []string{"100.127.255.254:80", "127.0.0.1:65535"} {
		uri := fmt.Sprintf("plebian://pair?addr=%s&code=%s", addr, code)
		q, err := qrcode.New(uri, qrcode.Medium)
		if err != nil {
			t.Fatal(err)
		}
		printed := q.ToSmallString(false)
		m, lib := fromTerminal(printed), modules(q)
		same := len(m) >= len(lib) && len(m)-len(lib) <= 1 && len(m[0]) == len(lib[0])
		for y := 0; same && y < len(m); y++ {
			for x := range m[y] {
				want := y < len(lib) && lib[y][x]
				if m[y][x] != want {
					same = false
				}
			}
		}
		if !same {
			t.Errorf("%s: the printed characters are not the library's modules", addr)
		}
		bmp, err := gozxing.NewBinaryBitmapFromImage(draw(lib, 4))
		if err != nil {
			t.Fatal(err)
		}
		res, err := zqr.NewQRCodeReader().Decode(bmp, map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_PURE_BARCODE: true})
		decoded := err == nil && res.GetText() == uri
		if !decoded {
			t.Errorf("%s: the printed modules do not decode to the link: %v", addr, err)
		}
		const n = 1000
		found := 0
		for i := 0; i < n; i++ {
			u := fmt.Sprintf("plebian://pair?addr=%s&code=%s", addr, newCode())
			if q, err := qrcode.New(u, qrcode.Medium); err == nil && located(fromTerminal(q.ToSmallString(false)), u) {
				found++
			}
		}
		fmt.Printf("PROBE {\"addr\":%q,\"version\":%d,\"terminal_rows\":%d,\"columns\":%d,\"printed_is_modules\":%v,\"decoded\":%v,\"zxing_located\":\"%d/%d\"}\n",
			addr, q.VersionNumber, strings.Count(printed, "\n"), len(m[0]), same, decoded, found, n)
	}
}
