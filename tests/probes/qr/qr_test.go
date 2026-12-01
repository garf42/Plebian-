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

func TestPairingQR(t *testing.T) {
	b := make([]byte, 16) // NewPairCode's 128 bits
	rand.Read(b)
	code := strings.TrimRight(base32.StdEncoding.EncodeToString(b), "=")
	for _, addr := range []string{"100.127.255.254:80", "127.0.0.1:65535"} {
		uri := fmt.Sprintf("plebian://pair?addr=%s&code=%s", addr, code)
		q, err := qrcode.New(uri, qrcode.Medium)
		if err != nil {
			t.Fatal(err)
		}
		printed := q.ToSmallString(false)
		m := fromTerminal(printed)
		bmp, err := gozxing.NewBinaryBitmapFromImage(draw(m, 4))
		if err != nil {
			t.Fatal(err)
		}
		res, err := zqr.NewQRCodeReader().Decode(bmp, nil)
		if err != nil {
			t.Errorf("%s: the printed code does not decode: %v", addr, err)
			continue
		}
		fmt.Printf("PROBE {\"addr\":%q,\"version\":%d,\"terminal_rows\":%d,\"columns\":%d,\"decoded\":%v}\n",
			addr, q.VersionNumber, strings.Count(printed, "\n"), len(m[0]), res.GetText() == uri)
		if res.GetText() != uri {
			t.Errorf("%s: decoded %q, printed %q", addr, res.GetText(), uri)
		}
	}
}
