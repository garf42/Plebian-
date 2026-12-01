package firmware

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// D9, D10 (n.firmware): the agent's omi skill (server/tools/skills/omi/SKILL.md) describes the
// Omi release firmware/omi.pin names. It cites that tag and commit, every cited file by its
// path from the repository's root; and each value it takes from the tag's firmware is the
// value of the copies here (which firmware/build.sh checks equal to the tag's: button.c,
// omi.conf, main.c, haptic.c, battery_guard.h, safe_mode.c), in the line that states it,
// beside the constant it cites. Moving the pin without the skill goes red, and so does a
// value the pin changes to one the skill happens to state elsewhere.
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
	mainC, haptic, guard, safe := read("omi/main.c"), read("omi/haptic.c"), read("omi/battery_guard.h"), read("omi/safe_mode.c")
	value := func(src, re string) string {
		m := regexp.MustCompile(re).FindStringSubmatch(src)
		if m == nil {
			t.Fatalf("the pinned source has no %s", re)
		}
		return m[1]
	}
	lines := strings.Split(skill, "\n")
	// stated: one line of the skill holds every part.
	stated := func(parts ...string) {
		t.Helper()
		for _, l := range lines {
			ok := true
			for _, p := range parts {
				ok = ok && strings.Contains(l, p)
			}
			if ok {
				return
			}
		}
		t.Errorf("the omi skill has no line stating %q", parts)
	}
	ms := func(v string) string { n, _ := strconv.Atoi(v); return strconv.Itoa(n/1000) + " s" }

	tag, commit := value(pin, `(?m)^OMI_TAG=(\S+)`), value(pin, `(?m)^OMI_COMMIT=(\S+)`)
	stated(tag, commit)
	if !strings.Contains(skill, "omi@"+commit[:7]) {
		t.Errorf("the omi skill cites no omi@%s", commit[:7])
	}

	tap, double, long := value(button, `#define TAP_THRESHOLD (\d+)`), value(button, `#define DOUBLE_TAP_WINDOW (\d+)`), value(button, `#define LONG_PRESS_TIME (\d+)`)
	stated("shorter than "+tap+" ms", "within "+double+" ms", "hold of "+long+" ms", "TAP_THRESHOLD "+tap, "DOUBLE_TAP_WINDOW "+double, "LONG_PRESS_TIME "+long)
	stated("Off: hold the button "+long+" ms", "LONG_PRESS_TIME "+long)

	stated("CONFIG_BT_MAX_CONN=" + value(conf, `(?m)^CONFIG_BT_MAX_CONN=(\d+)`))
	vad := value(conf, `(?m)^CONFIG_OMI_VAD_HOLD_MS=(\d+)`)
	stated(ms(vad)+" of quiet", "CONFIG_OMI_VAD_HOLD_MS "+vad)
	stated(value(conf, `(?m)^CONFIG_BT_DIS_MODEL=("[^"]+")`), "`"+value(conf, `(?m)^CONFIG_BT_DIS_FW_REV_STR="([^"]+)"`)+"`", "CONFIG_BT_DIS_MODEL", "CONFIG_BT_DIS_FW_REV_STR")
	stated(`advertises as `+value(conf, `(?m)^CONFIG_BT_DEVICE_NAME=("[^"]+")`), "CONFIG_BT_DEVICE_NAME")

	full := value(mainC, `#define BATTERY_FULL_THRESHOLD_PERCENT (\d+)`)
	stated("level at "+full+"% or more", "BATTERY_FULL_THRESHOLD_PERCENT "+full)
	boot := value(mainC, `haptic_init\(\);[\s\S]*?play_haptic_milli\((\d+)\);`)
	stated("buzzes once ("+boot+" ms)", "play_haptic_milli("+boot+") at boot")
	tick := value(mainC, `set_led_state\(\);\s*k_msleep\((\d+)\);`)
	stated("the main loop's k_msleep("+tick+")", "set_led_state")

	var levels []string
	for _, m := range regexp.MustCompile(`case (\d):\s*play_haptic_milli\((\d+)\);`).FindAllStringSubmatch(haptic, -1) {
		levels = append(levels, "play_haptic_milli("+m[2]+")")
		if m[1] == "3" {
			stated("the long buzz (" + m[2] + " ms)")
		}
	}
	if len(levels) != 3 {
		t.Fatalf("haptic.c has %d levels, the skill states three", len(levels))
	}
	stated(append([]string{"three lengths"}, levels...)...)

	mv, n := value(guard, `#define BATTERY_CRITICAL_MV (\d+)`), value(guard, `#define BATTERY_CRITICAL_SAMPLES (\d+)`)
	stated("below "+mv+" mV", "BATTERY_CRITICAL_MV "+mv, "BATTERY_CRITICAL_SAMPLES "+n)

	hold := value(safe, `#define SAFE_ENTRY_HOLD_MS (\d+)`)
	stated("held "+ms(hold), "SAFE_ENTRY_HOLD_MS "+hold)
	flash := value(safe, `set_led_red\(true\);\s*k_msleep\((\d+)\);`)
	stated("short red flash ("+flash+" ms) once a second", "safe_mode_run")
	off := value(safe, `\+\+held >= (\d+)\)`)
	stated("hold it about "+off+" s", "safe_mode_run")

	// Every Omi citation names the pinned commit; every cited file is named by its path from
	// the repository's root (the skill's own place in the workspace, library/skills, aside).
	for _, m := range regexp.MustCompile(`omi@([0-9a-f]+)`).FindAllStringSubmatch(skill, -1) {
		if !strings.HasPrefix(commit, m[1]) {
			t.Errorf("the omi skill cites omi@%s, not the pinned commit", m[1])
		}
	}
	for _, m := range regexp.MustCompile("`([^`\\s]+\\.(?:c|h|dart|mdx|jsx|conf|arb|md|patch)|[^`\\s]*Kconfig)`").FindAllStringSubmatch(skill, -1) {
		if !regexp.MustCompile(`^(omi|app|docs|firmware|server|library/skills)/`).MatchString(m[1]) {
			t.Errorf("the omi skill cites %s, not a path from the repository's root", m[1])
		}
	}
}
