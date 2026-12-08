package firmware

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// D9, D10, D20 (n.firmware): the agent's omi skill (server/tools/skills/omi/SKILL.md) describes
// the Omi release firmware/omi.pin names. It cites that tag and commit, and every cited file by
// its path from the repository's root (that each file it cites under omi@ is in the tag's tree,
// firmware/build.sh checks: D21). The values below, each taken from the copies here (which
// firmware/build.sh checks equal to the tag's: button.c, omi.conf, main.c, haptic.c,
// battery_guard.h, safe_mode.c, transport.c, dock_wake.c, Kconfig,
// cv1-bootloader-policy.json), are in the line that states them, beside the constant or
// citation that line gives; a value stated in several lines is held in each. A few sentences
// are held only as text beside the source construct they describe (the light's colours, the
// press during the dock flash, the dark undock, the bootloader gate and the stock-MCUboot
// advice); their sense is not. Moving the pin without the skill goes red, and so does a value
// the pin changes to one the skill happens to state elsewhere.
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
	transport, dock := read("omi/transport.c"), read("omi/dock_wake.c")
	kconfig, policy := read("omi/Kconfig"), read("omi/cv1-bootloader-policy.json")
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
	// every: each match of re's group in the skill is want, and there are at least n.
	every := func(re, want string, n int) {
		t.Helper()
		ms := regexp.MustCompile(re).FindAllStringSubmatch(skill, -1)
		for _, m := range ms {
			if m[1] != want {
				t.Errorf("the omi skill states %q; the pinned source gives %s", m[0], want)
			}
		}
		if len(ms) < n {
			t.Errorf("the omi skill states %s %d times, not the %d it holds", re, len(ms), n)
		}
	}
	num := func(v string) int { n, _ := strconv.Atoi(v); return n }
	ms := func(v string) string { return strconv.Itoa(num(v)/1000) + " s" }
	// A connection interval counts 1.25 ms units, a supervision timeout 10 ms units (Bluetooth
	// Core Specification, Vol 6, Part B, 4.5.1 and 4.5.2).
	interval := func(v string) string { return strconv.FormatFloat(float64(num(v))*1.25, 'f', -1, 64) }

	tag, commit := value(pin, `(?m)^OMI_TAG=(\S+)`), value(pin, `(?m)^OMI_COMMIT=(\S+)`)
	stated(tag, commit)
	if !strings.Contains(skill, "omi@"+commit[:7]) {
		t.Errorf("the omi skill cites no omi@%s", commit[:7])
	}

	tap, double, long := value(button, `#define TAP_THRESHOLD (\d+)`), value(button, `#define DOUBLE_TAP_WINDOW (\d+)`), value(button, `#define LONG_PRESS_TIME (\d+)`)
	stated("shorter than "+tap+" ms", "within "+double+" ms", "hold of "+long+" ms", "TAP_THRESHOLD "+tap, "DOUBLE_TAP_WINDOW "+double, "LONG_PRESS_TIME "+long)
	buzz := value(button, `void turnoff_all\(\)\s*\{[^}]*?play_haptic_milli\((\d+)\);`)
	stated("Off: hold the button "+long+" ms ("+ms(long)+")", "one "+buzz+" ms buzz", "LONG_PRESS_TIME "+long, "turnoff_all play_haptic_milli("+buzz+")")
	// A double-tap while audio streams waits for the frame captured at the tap; a failed send is
	// retried (button.c notify_double_tap, send_tap).
	wait, retries, apart := value(button, `\.due = k_uptime_get\(\) \+ \(frame \? (\d+) : 0\)`), value(button, `tap->retries < (\d+)`), value(button, `tap->due = k_uptime_get\(\) \+ (\d+);`)
	stated("or "+ms(wait)+" after it is recognised at the latest", "refuses as busy or full is tried again up to "+retries+" times, "+apart+" ms apart", "notify_double_tap", "send_tap", "notify_can_retry")

	links := value(conf, `(?m)^CONFIG_BT_MAX_CONN=(\d+)`)
	stated("allows "+links+" connection", "CONFIG_BT_MAX_CONN="+links)
	vad := value(conf, `(?m)^CONFIG_OMI_VAD_HOLD_MS=(\d+)`)
	stated(ms(vad)+" of quiet", "CONFIG_OMI_VAD_HOLD_MS "+vad)
	stated(value(conf, `(?m)^CONFIG_BT_DIS_MODEL=("[^"]+")`), "`"+value(conf, `(?m)^CONFIG_BT_DIS_FW_REV_STR="([^"]+)"`)+"`", "CONFIG_BT_DIS_MODEL", "CONFIG_BT_DIS_FW_REV_STR")
	// The default name: CONFIG_BT_DEVICE_NAME, a space and the unit id's last digits (transport.c
	// prepare_default_device_name).
	name, digits := value(conf, `(?m)^CONFIG_BT_DEVICE_NAME="([^"]+)"`), value(transport, `CONFIG_BT_DEVICE_NAME " %\.(\d+)s"`)
	stated("advertises as `"+name+" "+strings.Repeat("X", num(digits))+"`", `"`+name+`", a space and the last `+digits+" hex digits", "CONFIG_BT_DEVICE_NAME", "prepare_default_device_name")

	// What the Omi asks of the link: steady from omi.conf's preferred parameters, fast while
	// the phone reads stored audio (transport.c steady_conn_params, fast_conn_params).
	value(transport, `steady_conn_params = \{\s*\.interval_min = (CONFIG_BT_PERIPHERAL_PREF_MIN_INT),\s*\.interval_max = CONFIG_BT_PERIPHERAL_PREF_MAX_INT,\s*\.latency = CONFIG_BT_PERIPHERAL_PREF_LATENCY,\s*\.timeout = CONFIG_BT_PERIPHERAL_PREF_TIMEOUT,`)
	lo, hi, sup := value(conf, `(?m)^CONFIG_BT_PERIPHERAL_PREF_MIN_INT=(\d+)`), value(conf, `(?m)^CONFIG_BT_PERIPHERAL_PREF_MAX_INT=(\d+)`), value(conf, `(?m)^CONFIG_BT_PERIPHERAL_PREF_TIMEOUT=(\d+)`)
	fast, fastMax := value(transport, `fast_conn_params = \{\s*\.interval_min = (\d+),`), value(transport, `fast_conn_params = \{\s*\.interval_min = \d+,\s*\.interval_max = (\d+),`)
	if fast != fastMax {
		t.Errorf("transport.c's fast interval is %s to %s units; the skill states one", fast, fastMax)
	}
	gone := ms(strconv.Itoa(num(sup) * 10))
	stated("every "+interval(lo)+"-"+interval(hi)+" ms", "given up after "+gone+" without one", "every "+interval(fast)+" ms while the phone reads its stored audio", "shows "+gone+" after",
		"CONFIG_BT_PERIPHERAL_PREF_MIN_INT "+lo, "CONFIG_BT_PERIPHERAL_PREF_MAX_INT "+hi, "CONFIG_BT_PERIPHERAL_PREF_TIMEOUT "+sup, "fast_conn_params interval "+fast)

	conn, idle := value(transport, `#define BATTERY_REFRESH_INTERVAL_CONNECTED (\d+)`), value(transport, `#define BATTERY_REFRESH_INTERVAL_DISCONNECTED (\d+)`)
	stated("sends its level every "+ms(conn), "BATTERY_REFRESH_INTERVAL_CONNECTED "+conn)
	stated("every "+ms(conn)+" while linked and every "+ms(idle)+" while not", "BATTERY_REFRESH_INTERVAL_CONNECTED "+conn, "BATTERY_REFRESH_INTERVAL_DISCONNECTED "+idle)

	// A powered-off Omi set on the dock (dock_wake.c play_dock_ack).
	ack, duty := value(dock, `#define DOCK_WAKE_ACK_MS (\d+)U`), value(dock, `#define DOCK_WAKE_LED_DUTY_PCT (\d+)U`)
	led := strings.ToLower(value(dock, `set_led_pwm\(LED_([A-Z]+), DOCK_WAKE_LED_DUTY_PCT\)`))
	stated("flashes "+led+" once, dim ("+duty+"%), for "+ack+" ms", "DOCK_WAKE_ACK_MS "+ack, "DOCK_WAKE_LED_DUTY_PCT "+duty, "play_dock_ack")
	// A press during the flash promotes to a normal start; a wake on the dock's power falling
	// (taken off it) re-arms in silence (dock_wake.c play_dock_ack, dock_wake_classify).
	value(dock, `play_dock_ack\(void\)(?:[^\n]|\n[^}])*?if \(gpio_pin_get_dt\(&usr_btn\) > 0\) \{\s*(promoted) = true;`)
	rearm := value(dock, `prev_vin_arm == DOCK_WAKE_ARM_LOW\) \{\s*return (DOCK_WAKE_ACTION_SILENT_REARM);`)
	stated("a press during the flash starts it", "Taken off the dock it stays dark", "play_dock_ack", rearm)

	full := value(mainC, `#define BATTERY_FULL_THRESHOLD_PERCENT (\d+)`)
	stated("level at "+full+"% or more", "BATTERY_FULL_THRESHOLD_PERCENT "+full)
	every(`(?:level at|docked below) (\d+)%`, full, 3)
	boot := value(mainC, `haptic_init\(\);[\s\S]*?play_haptic_milli\((\d+)\);`)
	stated("buzzes once ("+boot+" ms)", "play_haptic_milli("+boot+") at boot")
	tick := value(mainC, `set_led_state\(\);\s*k_msleep\((\d+)\);`)
	stated("sets the light every "+ms(tick), "the main loop's k_msleep("+tick+")", "set_led_state")
	// Off the charger, with the clock set: one colour linked, another not (main.c set_led_state).
	colours := regexp.MustCompile(`\} else \{\s*(\w+) = is_connected;\s*(\w+) = !is_connected;`).FindStringSubmatch(mainC)
	if colours == nil {
		t.Fatal("main.c's set_led_state has no colour for linked and another for not")
	}
	stated("Solid "+colours[1]+": linked to a phone", "Solid "+colours[2]+": no phone", colours[1]+" = is_connected", colours[2]+" = !is_connected", "set_led_state")

	var levels []string
	for _, m := range regexp.MustCompile(`case (\d):\s*play_haptic_milli\((\d+)\);`).FindAllStringSubmatch(haptic, -1) {
		levels = append(levels, "play_haptic_milli("+m[2]+")")
		if m[1] == "3" {
			stated("the long buzz (" + m[2] + " ms)")
			stated("a double-tap with no phone linked plays the "+m[2]+" ms buzz", "`firmware/long-buzz.patch`")
		}
	}
	if len(levels) != 3 {
		t.Fatalf("haptic.c has %d levels, the skill states three", len(levels))
	}
	stated(append([]string{"three lengths"}, levels...)...)

	mv, n := value(guard, `#define BATTERY_CRITICAL_MV (\d+)`), value(guard, `#define BATTERY_CRITICAL_SAMPLES (\d+)`)
	stated(n+" readings in a row below "+mv+" mV", "BATTERY_CRITICAL_MV "+mv, "BATTERY_CRITICAL_SAMPLES "+n)

	hold := value(safe, `#define SAFE_ENTRY_HOLD_MS (\d+)`)
	stated("held "+ms(hold), "SAFE_ENTRY_HOLD_MS "+hold)
	stated("A hold of "+ms(hold), "SAFE_ENTRY_HOLD_MS "+hold)
	every(`(?:hold of|held) (\d+ s)\b`, ms(hold), 2)
	limit := value(kconfig, `config OMI_SAFE_MODE_BOOT_LIMIT\n(?:[^\n]*\n)*?\s*default (\d+)`)
	good := value(kconfig, `config OMI_SAFE_MODE_GOOD_UPTIME_S\n(?:[^\n]*\n)*?\s*default (\d+)`)
	stated("more than "+limit+" starts in a row", "before "+good+" s of running well", "OMI_SAFE_MODE_BOOT_LIMIT default "+limit, "OMI_SAFE_MODE_GOOD_UPTIME_S default "+good)
	flash := value(safe, `set_led_red\(true\);\s*k_msleep\((\d+)\);`)
	stated("short red flash ("+flash+" ms) once a second", "safe_mode_run")
	off := value(safe, `\+\+held >= (\d+)\)`)
	stated("hold it about "+off+" s", "safe_mode_run")

	// Firmware for a pendant on an approved bootloader only. The loaders the tag's policy
	// approves, each by its digest's first 8 hex digits; the pendant's identity characteristic
	// (transport.c boot_identity_characteristic_uuid); the gate and Omi's advice for a stock
	// MCUboot, each with its citation.
	var loaders struct {
		Approved []string `json:"approved_boot_sha256"`
	}
	if err := json.Unmarshal([]byte(policy), &loaders); err != nil || len(loaders.Approved) == 0 {
		t.Fatalf("the tag's policy approves no bootloader: %v", err)
	}
	approves := []string{"approves " + strconv.Itoa(len(loaders.Approved)) + " installed bootloaders", "cv1-bootloader-policy.json", "approved_boot_sha256"}
	for _, d := range loaders.Approved {
		approves = append(approves, "`"+d[:8]+"…`")
	}
	stated(approves...)
	uuid := value(transport, `boot_identity_characteristic_uuid =\s*BT_UUID_INIT_128\(BT_UUID_128_ENCODE\(0x([0-9A-F]+),`)
	stated("characteristic "+uuid, "a missing or failed reading means unknown, not a bad bootloader", "gatt-map.md", "Installed bootloader identity")
	stated("whose bootloader the package does not name, or which reports none, is offered nothing: no **Firmware**", "`app/lib/link.dart` checkFirmware, Link.firmware",
		"the server answers the package and its images only to one the package names", "`server/api/API.md`")
	stated("an update belongs to the link it began on", "a drop while it uploads ends it as **Failed** with nothing more written", "another Omi attached ends it too, with nothing more written to the first", "`app/lib/device/smp.dart` dfu")
	stated("recommend a controlled wired bootloader reflash, or a return where that cannot be done, and no further updates over Bluetooth", "for an owner that goes through Omi's support", "cv1-manufacturing-and-field-recovery.md", `"Fielded stock 3.0.21 units"`)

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
