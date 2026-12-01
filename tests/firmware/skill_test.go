package firmware

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// D9 (n.firmware): the agent's omi skill (server/tools/skills/omi/SKILL.md) describes the
// Omi release firmware/omi.pin names: it cites that tag and commit, and the button's times,
// the one phone link, the quiet pause, and the model and firmware revision the Omi reports
// are the values of the tag's own button.c and omi.conf (the copies here, which
// firmware/build.sh checks equal to the tag's). Moving the pin without the skill goes red.
func TestOmiSkillMatchesPin(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	skill := read("../../server/tools/skills/omi/SKILL.md")
	pin, button, conf := read("../../firmware/omi.pin"), read("omi/button.c"), read("omi/omi.conf")
	value := func(src, re string) string {
		m := regexp.MustCompile(re).FindStringSubmatch(src)
		if m == nil {
			t.Fatalf("the pinned source has no %s", re)
		}
		return m[1]
	}
	want := []string{
		value(pin, `(?m)^OMI_TAG=(\S+)`),
		value(pin, `(?m)^OMI_COMMIT=(\S+)`),
		"omi@" + value(pin, `(?m)^OMI_COMMIT=(\S{7})`),
		value(button, `#define TAP_THRESHOLD (\d+)`) + " ms",
		value(button, `#define DOUBLE_TAP_WINDOW (\d+)`) + " ms",
		value(button, `#define LONG_PRESS_TIME (\d+)`) + " ms",
		"CONFIG_BT_MAX_CONN=" + value(conf, `(?m)^CONFIG_BT_MAX_CONN=(\d+)`),
		"CONFIG_OMI_VAD_HOLD_MS " + value(conf, `(?m)^CONFIG_OMI_VAD_HOLD_MS=(\d+)`),
		value(conf, `(?m)^CONFIG_BT_DIS_MODEL=("[^"]+")`),
		"`" + value(conf, `(?m)^CONFIG_BT_DIS_FW_REV_STR="([^"]+)"`) + "`",
	}
	for _, w := range want {
		if !strings.Contains(skill, w) {
			t.Errorf("the omi skill does not state the pinned release's %s", w)
		}
	}
	// Every Omi citation names the pinned commit.
	for _, m := range regexp.MustCompile(`omi@([0-9a-f]+)`).FindAllStringSubmatch(skill, -1) {
		if !strings.HasPrefix(value(pin, `(?m)^OMI_COMMIT=(\S+)`), m[1]) {
			t.Errorf("the omi skill cites omi@%s, not the pinned commit", m[1])
		}
	}
}
