package feeds

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"

	"plebian/server/config"
	"plebian/server/store"
	"plebian/server/underlay"
	"plebian/server/watch"
)

const calendarSecret = "calendar" // a secret iCal address is a credential

// Calendar is the calendar feed: an iCalendar URL fetched conditionally (ETag /
// Last-Modified) at half the owner's usual time to answer. An entry lands when written,
// again when edited (the newer row covers it), and again as each instance comes due,
// early by the owner's usual time to answer, so a due entry can't slip past one stop
// window.
type Calendar struct {
	L       *Lander
	Watch   *watch.Watch
	Secrets *config.Secrets
	HTTP    *http.Client
	Usual   func(ctx context.Context) time.Duration
	Loc     func(ctx context.Context) *time.Location // floating times are the owner's
	Log     *log.Logger

	once sync.Once
	kick chan struct{}
	mu   sync.Mutex
	body []byte // the last feed fetched, for due landings between fetches
}

func (c *Calendar) init() { c.once.Do(func() { c.kick = make(chan struct{}, 1) }) }

// Connect checks the URL with one fetch, keeps it and restarts the feed with it.
func (c *Calendar) Connect(ctx context.Context, url string) error {
	c.init()
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "webcal://") {
		return fmt.Errorf("not an iCalendar URL")
	}
	url = strings.Replace(url, "webcal://", "https://", 1)
	body, _, err := c.fetch(ctx, url, calCursor{})
	if err != nil {
		return err
	}
	if _, err := ical.NewDecoder(bytes.NewReader(body)).Decode(); err != nil {
		return fmt.Errorf("not an iCalendar feed: %w", err)
	}
	if err := c.Secrets.Set(calendarSecret, url); err != nil {
		return err
	}
	setCursor(ctx, c.L.S, "calendar", "{}")
	select {
	case c.kick <- struct{}{}:
	default:
	}
	return nil
}

type calCursor struct {
	ETag         string `json:"etag"`
	LastModified string `json:"last_modified"`
}

func (c *Calendar) fetch(ctx context.Context, url string, cur calCursor) ([]byte, calCursor, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, cur, err
	}
	if cur.ETag != "" {
		req.Header.Set("If-None-Match", cur.ETag)
	}
	if cur.LastModified != "" {
		req.Header.Set("If-Modified-Since", cur.LastModified)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, cur, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, cur, nil
	}
	if resp.StatusCode != 200 {
		return nil, cur, fmt.Errorf("calendar feed answered %d", resp.StatusCode)
	}
	b, err := store.ReadAllLimit(resp.Body, 64<<20)
	if err != nil {
		return nil, cur, err
	}
	io.Copy(io.Discard, resp.Body)
	return b, calCursor{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")}, nil
}

// Run fetches and lands until ctx ends.
func (c *Calendar) Run(ctx context.Context) {
	c.init()
	for ctx.Err() == nil {
		url := c.Secrets.Get(calendarSecret)
		if url == "" {
			select {
			case <-ctx.Done():
				return
			case <-c.kick:
			}
			continue
		}
		if err := c.Tick(ctx, url); err != nil && c.Log != nil {
			c.Log.Printf("calendar: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		case <-c.L.Clock.After(c.L.Clock.Now().Add(c.Usual(ctx) / 2)):
		}
	}
}

// Tick is one fetch: what changed lands, then whatever comes due lands.
func (c *Calendar) Tick(ctx context.Context, url string) error {
	var cur calCursor
	json.Unmarshal([]byte(cursor(ctx, c.L.S, "calendar")), &cur)
	body, next, err := c.fetch(ctx, url, cur)
	if err != nil {
		return err
	}
	if body != nil {
		c.mu.Lock()
		c.body = body
		c.mu.Unlock()
		if err := c.written(ctx, body); err != nil {
			return err
		}
		b, _ := json.Marshal(next)
		setCursor(ctx, c.L.S, "calendar", string(b))
	}
	c.mu.Lock()
	body = c.body
	c.mu.Unlock()
	if body == nil {
		// After a restart the last feed is the newest calendar original landed.
		if sha := newest(ctx, c.L.S, "calendar", "blob"); sha != "" {
			body, _ = c.L.S.Blobs.Get(ctx, sha)
		}
	}
	if body == nil {
		return nil
	}
	return c.due(ctx, body)
}

type entry struct {
	key     string // UID and RECURRENCE-ID
	uid     string
	start   time.Time
	end     time.Time
	ev      ical.Event
	allDay  bool
	text    string
	speaker string

	// The recurrence set (RFC 5545 3.8.5): DTSTART, the RRULE expanded in wall time and
	// placed by zone (an UNTIL in UTC bounds the instants), the RDATEs, less the EXDATEs
	// and the instances overrides replace (3.8.4.4), as Unix seconds.
	zone   zone
	rule   *rrule.RRule
	until  time.Time
	rdates []time.Time
	except map[int64]bool

	// Each instance's span: calendar days in the entry's zone, then exact time.
	days  int
	exact time.Duration
}

// endOf is the end of the instance that starts at st: its calendar days on in the entry's
// zone (a day across a clock change ends at the same local time), then its exact time.
func (e entry) endOf(st time.Time) time.Time {
	if e.days != 0 {
		w := st.UTC().Add(e.zone(st)) // st's local time, its fields read as UTC
		st = e.zone.at(w.AddDate(0, 0, e.days))
	}
	return st.Add(e.exact)
}

// nominal reads a DURATION (3.3.6) as its calendar days (a week is seven) and the exact
// time beyond them.
func nominal(p *ical.Prop) (days int, exact time.Duration, err error) {
	d, err := p.Duration()
	if err != nil {
		return 0, 0, err
	}
	v := strings.ToUpper(p.Value)
	if date, _, _ := strings.Cut(strings.TrimLeft(v, "+-P"), "T"); date != "" {
		n, err := strconv.Atoi(date[:len(date)-1])
		if err != nil {
			return 0, d, nil // shortcut: a value outside 3.3.6's grammar that go-ical reads stays exact time
		}
		if days = n; date[len(date)-1] == 'W' {
			days = 7 * n
		}
		if strings.HasPrefix(v, "-") {
			days = -days
		}
	}
	return days, d - time.Duration(days)*24*time.Hour, nil
}

func (c *Calendar) entries(ctx context.Context, body []byte) ([]entry, error) {
	cal, err := ical.NewDecoder(bytes.NewReader(body)).Decode()
	if err != nil {
		return nil, err
	}
	loc := c.Loc(ctx)
	zs := zones{owner: loc, defined: map[string]vzone{}}
	for _, tz := range cal.Children {
		if id := tz.Props.Get(ical.PropTimezoneID); tz.Name == ical.CompTimezone && id != nil {
			if z, err := newVzone(tz); err == nil {
				zs.defined[id.Value] = z
			}
		}
	}
	var out []entry
	replaced := map[string][]time.Time{} // UID → the instances its overrides replace
	for _, ev := range cal.Events() {
		uid := ev.Props.Get(ical.PropUID)
		ds := ev.Props.Get(ical.PropDateTimeStart)
		if uid == nil || ds == nil {
			continue
		}
		key := uid.Value
		if rid := ev.Props.Get(ical.PropRecurrenceID); rid != nil {
			key += "/" + rid.Value
			if w, z, err := zs.when(rid, rid.Value); err == nil {
				replaced[uid.Value] = append(replaced[uid.Value], z.at(w))
			}
		}
		wall, z, err := zs.when(ds, ds.Value)
		if err != nil {
			continue
		}
		start := z.at(wall)
		allDay := ds.ValueType() == ical.ValueDate || len(ds.Value) == len("20060102")
		e := entry{key: key, uid: uid.Value, start: start, ev: ev, allDay: allDay, speaker: "calendar", zone: z, except: map[int64]bool{}}
		// The span (3.6.1): a DTEND is exact time from DTSTART, or calendar days when both
		// are DATEs; a DURATION's days and weeks are calendar days and the rest exact
		// (3.3.6); with neither, a DATE lasts its one day and a DATE-TIME ends as it starts.
		if p := ev.Props.Get(ical.PropDateTimeEnd); p != nil {
			if w, z, err := zs.when(p, p.Value); err == nil {
				if allDay && len(p.Value) == len("20060102") {
					e.days = int(w.Sub(wall) / (24 * time.Hour))
				} else {
					e.exact = z.at(w).Sub(start)
				}
			}
		} else if p := ev.Props.Get(ical.PropDuration); p != nil {
			e.days, e.exact, _ = nominal(p)
		} else if allDay {
			e.days = 1
		}
		e.end = e.endOf(start)
		end := e.end
		if r := ev.Props.Get(ical.PropRecurrenceRule); r != nil {
			e.rule, e.until, _ = recurrence(r, wall) // a rule that does not parse leaves DTSTART alone
		}
		e.rdates, _ = zs.instants(ev.Props.Values(ical.PropRecurrenceDates))
		ex, _ := zs.instants(ev.Props.Values(ical.PropExceptionDates))
		for _, t := range ex {
			e.except[t.Unix()] = true
		}
		if o := ev.Props.Get(ical.PropOrganizer); o != nil {
			e.speaker = strings.TrimPrefix(strings.TrimPrefix(o.Value, "mailto:"), "MAILTO:")
			if cn := o.Params.Get(ical.ParamCommonName); cn != "" {
				e.speaker = cn + " <" + e.speaker + ">"
			}
		}
		e.text = describe(ev, start, end, allDay, loc)
		out = append(out, e)
	}
	for _, e := range out {
		if e.ev.Props.Get(ical.PropRecurrenceID) == nil {
			for _, t := range replaced[e.uid] {
				e.except[t.Unix()] = true
			}
		}
	}
	return out, nil
}

// starts returns the instances of e's recurrence set that start in [a, b].
func (e entry) starts(a, b time.Time) []time.Time {
	all := append([]time.Time{e.start}, e.rdates...)
	if e.rule != nil {
		// A wall time lies within a day of its instant: a UTC offset is under 24 hours
		// (RFC 5545 3.3.14), so this window of wall times holds every instance in [a, b].
		for _, w := range e.rule.Between(a.UTC().Add(-24*time.Hour), b.UTC().Add(24*time.Hour), true) {
			if t := e.zone.at(w); e.until.IsZero() || !t.After(e.until) {
				all = append(all, t)
			}
		}
	}
	var out []time.Time
	for _, t := range all {
		if !t.Before(a) && !t.After(b) && !e.except[t.Unix()] && !slices.ContainsFunc(out, t.Equal) {
			out = append(out, t)
		}
	}
	return out
}

// recurrence reads an RRULE whose DTSTART is the wall time start (fields read as UTC). An
// UNTIL in UTC names an instant (3.3.10), so it comes off the rule and bounds the instants
// instead; a floating or DATE UNTIL is a wall time and stays.
func recurrence(p *ical.Prop, start time.Time) (*rrule.RRule, time.Time, error) {
	ro, err := rrule.StrToROption(p.Value)
	if err != nil {
		return nil, time.Time{}, err
	}
	var until time.Time
	for _, part := range strings.Split(p.Value, ";") {
		if k, v, _ := strings.Cut(part, "="); k == "UNTIL" && strings.HasSuffix(v, "Z") {
			until, ro.Until = ro.Until, time.Time{}
		}
	}
	if ro.Until.IsZero() {
		// rrule-go ends a rule with no UNTIL 2^63 ns (about 292 years) after DTSTART; RFC
		// 5545's runs on (3.3.10), here to the last year rrule-go represents. A VTIMEZONE
		// observance from 1601, as Windows zones are written, needs it.
		ro.Until = time.Date(rrule.MAXYEAR, 12, 31, 23, 59, 59, 0, time.UTC)
	}
	ro.Dtstart = start
	r, err := rrule.NewRRule(*ro)
	return r, until, err
}

// zone gives a zone's UTC offset at an instant.
type zone func(t time.Time) time.Duration

func inLoc(l *time.Location) zone {
	return func(t time.Time) time.Duration {
		_, off := t.In(l).Zone()
		return time.Duration(off) * time.Second
	}
}

// at reads wall time w (its fields read as UTC) in z. Its instant lies within a day of w
// (a UTC offset is under 24 hours, 3.3.14): w is read in the offset a day before, unless
// that reading falls past a change and the offset a day after reads it; a local time a
// change skips or repeats is read in the offset before the change (3.3.5), which Go's
// time.Date does only for zones on one side of UTC.
func (z zone) at(w time.Time) time.Time {
	before, after := z(w.Add(-24*time.Hour)), z(w.Add(24*time.Hour))
	if t := w.Add(-before); z(t) == before || z(w.Add(-after)) != after {
		return t
	}
	return w.Add(-after)
}

// zones resolves a feed's TZIDs (RFC 5545 3.2.19): a tz database name through the tz
// database, any other through the VTIMEZONE the feed defines it with (3.6.5). A time with
// no TZID is floating, and a DATE a day, both read in the owner's zone (3.3.4, 3.3.5).
type zones struct {
	owner   *time.Location
	defined map[string]vzone
}

func (zs zones) zone(tzid string) (zone, error) {
	if tzid == "" {
		return inLoc(zs.owner), nil
	}
	if l, err := time.LoadLocation(tzid); err == nil {
		return inLoc(l), nil
	}
	if z, ok := zs.defined[tzid]; ok {
		return z.offset, nil
	}
	return nil, fmt.Errorf("TZID %q is neither a tz database name nor defined by a VTIMEZONE", tzid)
}

// when reads one DATE or DATE-TIME value of p (a PERIOD by its start, 3.3.9) as a wall
// time and the zone it is in.
func (zs zones) when(p *ical.Prop, v string) (time.Time, zone, error) {
	v, _, _ = strings.Cut(v, "/")
	switch {
	case len(v) == len("20060102"):
		w, err := time.Parse("20060102", v)
		return w, inLoc(zs.owner), err
	case strings.HasSuffix(v, "Z"):
		w, err := time.Parse("20060102T150405Z", v)
		return w, inLoc(time.UTC), err
	}
	w, err := time.Parse("20060102T150405", v)
	if err != nil {
		return w, nil, err
	}
	z, err := zs.zone(p.Params.Get(ical.ParamTimezoneID))
	return w, z, err
}

// instants reads every value of a list property (EXDATE 3.8.5.1, RDATE 3.8.5.2: one or
// more properties, each a comma-separated list) as instants.
func (zs zones) instants(ps []ical.Prop) ([]time.Time, error) {
	var out []time.Time
	for i := range ps {
		for _, v := range strings.Split(ps[i].Value, ",") {
			w, z, err := zs.when(&ps[i], v)
			if err != nil {
				return out, err
			}
			out = append(out, z.at(w))
		}
	}
	return out, nil
}

// vzone is a zone a feed defines (RFC 5545 3.6.5): its STANDARD and DAYLIGHT observances.
type vzone []*observance

// observance is one: the offset it ends (TZOFFSETFROM) and the one it starts (TZOFFSETTO),
// and its onsets (DTSTART, RRULE, RDATE), wall times in the offset it ends, expanded as
// far as asked.
type observance struct {
	from, to time.Duration
	next     func() (time.Time, bool)
	onsets   []time.Time
}

func newVzone(c *ical.Component) (vzone, error) {
	var z vzone
	for _, sub := range c.Children {
		if sub.Name != ical.CompTimezoneStandard && sub.Name != ical.CompTimezoneDaylight {
			continue
		}
		o := &observance{}
		var err error
		if o.from, err = utcOffset(sub.Props.Get(ical.PropTimezoneOffsetFrom)); err != nil {
			return nil, err
		}
		if o.to, err = utcOffset(sub.Props.Get(ical.PropTimezoneOffsetTo)); err != nil {
			return nil, err
		}
		ds := sub.Props.Get(ical.PropDateTimeStart)
		if ds == nil {
			return nil, errors.New("an observance without DTSTART")
		}
		start, err := time.Parse("20060102T150405", ds.Value)
		if err != nil {
			return nil, err
		}
		var set rrule.Set
		set.RDate(start)
		var until time.Time
		if r := sub.Props.Get(ical.PropRecurrenceRule); r != nil {
			rule, u, err := recurrence(r, start)
			if err != nil {
				return nil, err
			}
			set.RRule(rule)
			until = u
		}
		for _, p := range sub.Props.Values(ical.PropRecurrenceDates) {
			for _, v := range strings.Split(p.Value, ",") {
				t, err := time.Parse("20060102T150405", v)
				if err != nil {
					return nil, err
				}
				set.RDate(t)
			}
		}
		it := set.Iterator()
		o.next = func() (time.Time, bool) {
			t, ok := it()
			if ok && !until.IsZero() && t.Add(-o.from).After(until) {
				return time.Time{}, false
			}
			return t, ok
		}
		z = append(z, o)
	}
	if len(z) == 0 {
		return nil, errors.New("a VTIMEZONE without observances")
	}
	return z, nil
}

// utcOffset reads a UTC-OFFSET value (3.3.14): a sign, hhmm, and optional ss.
func utcOffset(p *ical.Prop) (time.Duration, error) {
	if p == nil || (len(p.Value) != 5 && len(p.Value) != 7) || (p.Value[0] != '+' && p.Value[0] != '-') {
		return 0, errors.New("an observance without a UTC offset")
	}
	n, err := strconv.Atoi((p.Value[1:] + "00")[:6])
	if err != nil {
		return 0, err
	}
	d := time.Duration(n/10000)*time.Hour + time.Duration(n/100%100)*time.Minute + time.Duration(n%100)*time.Second
	if p.Value[0] == '-' {
		d = -d
	}
	return d, nil
}

// latest returns the observance's last onset at or before wall time w.
func (o *observance) latest(w time.Time) (time.Time, bool) {
	for o.next != nil && (len(o.onsets) == 0 || !o.onsets[len(o.onsets)-1].After(w)) {
		t, ok := o.next()
		if !ok {
			o.next = nil
			break
		}
		o.onsets = append(o.onsets, t)
	}
	i := sort.Search(len(o.onsets), func(i int) bool { return o.onsets[i].After(w) })
	if i == 0 {
		return time.Time{}, false
	}
	return o.onsets[i-1], true
}

// offset is the UTC offset at instant u: the one the latest onset at or before u starts
// (an onset is a wall time in the offset it ends), or before every onset the one the
// first ends.
func (z vzone) offset(u time.Time) time.Duration {
	var cur, first *observance
	var on time.Time // cur's onset, as an instant
	for _, o := range z {
		if t, ok := o.latest(u.Add(o.from)); ok && (cur == nil || t.Add(-o.from).After(on)) {
			cur, on = o, t.Add(-o.from)
		}
		if len(o.onsets) > 0 && (first == nil || o.onsets[0].Add(-o.from).Before(first.onsets[0].Add(-first.from))) {
			first = o
		}
	}
	switch {
	case cur != nil:
		return cur.to
	case first != nil:
		return first.from
	}
	return 0
}

func text(ev ical.Event, name string) string {
	if p := ev.Props.Get(name); p != nil {
		if s, err := p.Text(); err == nil {
			return s
		}
		return p.Value
	}
	return ""
}

func describe(ev ical.Event, start, end time.Time, allDay bool, loc *time.Location) string {
	var b strings.Builder
	b.WriteString(text(ev, ical.PropSummary) + "\n")
	if allDay {
		fmt.Fprintf(&b, "when: %s (all day)\n", start.Format("2006-01-02"))
	} else {
		fmt.Fprintf(&b, "when: %s – %s\n", start.In(loc).Format(time.RFC3339), end.In(loc).Format(time.RFC3339))
	}
	if s := text(ev, ical.PropLocation); s != "" {
		fmt.Fprintf(&b, "where: %s\n", s)
	}
	if r := ev.Props.Get(ical.PropRecurrenceRule); r != nil {
		fmt.Fprintf(&b, "repeats: %s\n", r.Value)
	}
	if s, _ := ev.Status(); s != "" {
		fmt.Fprintf(&b, "status: %s\n", strings.ToLower(string(s)))
	}
	if s := text(ev, ical.PropDescription); s != "" {
		b.WriteString(s + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// written lands each entry as written; an edit lands as a newer row covering the old.
func (c *Calendar) written(ctx context.Context, body []byte) error {
	es, err := c.entries(ctx, body)
	if err != nil {
		return err
	}
	for _, e := range es {
		row := underlay.Row{Source: "calendar", Lines: Lines(e.speaker, e.start, e.text)}
		if _, _, err := c.L.Put(ctx, c.Watch, "calendar", "entry/"+e.key, e.start, e.end, row, body); err != nil {
			return err
		}
	}
	return nil
}

// due lands every instance whose start is within the owner's usual time to answer.
func (c *Calendar) due(ctx context.Context, body []byte) error {
	es, err := c.entries(ctx, body)
	if err != nil {
		return err
	}
	now := c.L.Clock.Now()
	until := now.Add(c.Usual(ctx))
	loc := c.Loc(ctx)
	for _, e := range es {
		if s, _ := e.ev.Status(); s == ical.EventCancelled {
			continue
		}
		for _, st := range e.starts(now, until) {
			en := e.endOf(st)
			row := underlay.Row{Source: "calendar", Lines: Lines(e.speaker, st, "due: "+describe(e.ev, st, en, e.allDay, loc))}
			if _, _, err := c.L.Put(ctx, c.Watch, "calendar", "due/"+e.key+"/"+st.UTC().Format(time.RFC3339), st, en, row, body); err != nil {
				return err
			}
		}
	}
	return nil
}
