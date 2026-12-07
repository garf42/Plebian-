# node: n.feeds

spec: PL-07 (mail, calendar, texts, silence watch); AG-04 (texts sign-in); AG-06 (silence watch); constitution src.mail, src.calendar, src.texts

## assume
[BINDING] origin: specified
- in: src.mail — IMAP for reading (IDLE), SMTP for sending, one account per connection
- in: src.calendar — an iCalendar feed URL
- in: src.texts — the Google Messages linked-device protocol
- in: n.browser — the Google session cookies from a throwaway context, for pairing the texts link
- in: n.store — the blob store, addressed by sha256: messages as received go there and nowhere else

## guarantee
[BINDING] origin: specified
- out: messages and calendar entries as received (raw bytes kept, attachments included), each with sender or organizer and wall time, handed to the underlay; send paths: an SMTP send and a text send, each only on an approved draft; questions from the silence watch
- mail lands on IDLE push; the IDLE is re-issued within 29 minutes
- calendar entries land when written and again as they come due; the feed is fetched conditionally (ETag / Last-Modified) at half the owner's usual time to answer, so a due entry can't slip past one stop window
- the texts link pairs from the cookies plus an emoji the owner taps on the phone; the app shows the emoji
- each feed's silence watch opens one question when a quiet runs longer than the longest quiet that feed has ever had
- a mail draft is the complete message, Date and Message-ID included, so the bytes sent are the bytes shown; nothing re-sends a message on its own

## oracle
type: relational
risk: semantic
fixtures: fixture IMAP/SMTP server, which can rebuild a mailbox under a new UIDVALIDITY (`tests/fixtures/mail`), fixture iCal feed with recurrences, time zones, edits and cancellations (`tests/fixtures/ical`), a fake Google Messages at libgm's own HTTP boundary — sign-in page, config, SignInGaia, RegisterRefresh, SendMessage, AckMessages, the ReceiveMessages long poll, and the phone's half of the UKEY2 pairing, its answers to ListConversations and ListMessages, and BROWSER_ACTIVE to a session that asks for its updates or on request, with a switch for Google not handing a later long poll what it pushed while none was open, one that holds token refreshes, one that fails the phone's next ListConversations, answering what libgm cannot read or nothing, one that holds the phone's answers to its next ListConversations, each listing the conversations as they stood when asked, and a text the phone keeps but pushes to no session (`tests/fixtures/texts`)

## metamorphic relations
[BINDING] origin: specified
- MR-1: deliver the same mailbox in two different orders ⇒ identical heard rows at the same wall times
- MR-2: re-serve an unchanged feed ⇒ nothing lands

## demons
- D1: a calendar entry lands once, never again as it comes due
  kill_test: tests/feeds/feeds_test.go TestCalendarDueLandsAgain
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Calendar.Tick returning before due) — feeds_test.go:128: written 2, due 0; want 2 and 1
  status: killed
- D2: SMTP or a text sends without an approved draft
  kill_test: tests/feeds/d2_test.go TestSMTPOnlyOnApprovedDraft, tests/feeds/texts_test.go TestTextOnlyOnApprovedDraft (and tests/acceptance TestA10)
  negative_check: seen red (re-run 2026-11-27) — d2_test.go:37: SMTP received 1 messages before any approval; text (2026-12-01, text_send classed a read) — texts_test.go:263: the phone sent 1 texts before any approval
  status: killed
- D3: the silence watch uses a fixed timeout
  kill_test: tests/feeds/feeds_test.go TestSilenceFromHistory
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Watch.Run firing at a fixed 10 minutes past the last landing, seen red again after the check at the longest moved its line) — feeds_test.go:206: waited 10s: history of 5m0s quiets: the watch to ask
  status: killed
- D4: the link shows an emoji other than the one its pairing handshake derived, or pairs before the owner's tap
  kill_test: tests/feeds/texts_test.go TestTextsPairOnShownEmoji
  negative_check: seen red (2026-12-01, a fixed emoji shown) — texts_test.go:124: the link shows "🦊"; the phone offers "📐"
  status: killed
- D5: a refreshed session token is not kept, so after a restart the link presents a revoked token and is signed out
  kill_test: tests/feeds/texts_test.go TestTextsRefreshKept
  negative_check: seen red (2026-12-01, nothing saved on AuthTokenRefreshed) — texts_test.go:209: waited 30s: the text after the restart; seen red again (2026-12-04, the same mutant through go test -overlay, the test now waiting for the link's first read-back before it stops, L0427) — texts_test.go:252: waited 30s: the text after the restart
  status: killed
- D6: texts that reach the long poll together arrive in one read, which libgm never parses, and the stream stalls
  kill_test: tests/feeds/texts_test.go TestTextsBurst
  negative_check: seen red (2026-12-01, the long poll handed to libgm as it arrives) — texts_test.go:227: waited 1m30s: 301 texts to land
  status: killed
- D7: the link's own reconnect wakes the feed, so a stream Google ends while the link stays paired is reconnected at once and without end, and each turn tells the app the card moved
  kill_test: tests/feeds/texts_test.go TestTextsStreamBackoff
  negative_check: seen red (2026-12-01, Changed called on every state set) — texts_test.go:280: the feed connected 1359 times in 3s after Google ended the stream
  status: killed
- D8: Google answering the long poll 401 leaves the link paired, so the card reads connected while no text can land
  kill_test: tests/feeds/texts_test.go TestTextsSignedOut
  negative_check: seen red (2026-12-01, a polling 401 not read as a sign-out) — texts_test.go:243: waited 30s: /control/poll: the link to unpair
  status: killed
- D9: the pairing is saved before the emoji clears, so the card reads the emoji after the link is paired (CI server run 46644560079, arm64)
  kill_test: tests/feeds/texts_test.go TestTextsPairOnShownEmoji
  negative_check: seen red (2026-12-01, a 300 ms pause between saving the pairing and clearing the emoji) — texts_test.go:136: tapped true; status "emoji 🍩"
  status: killed
- D10: a text's stamp is read as milliseconds, so it lands a thousand times further from the epoch than Google Messages stamped it
  kill_test: tests/feeds/texts_test.go TestTextsLand
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, time.UnixMilli for the message's Timestamp) — texts_test.go:169: row c-dale/m1 at 58892-07-23T04:40:00Z
  status: killed
- D11: every message the long poll carries lands, so the owner's own sends land as someone else's heard words
  kill_test: tests/feeds/texts_test.go TestTextsLand
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, the 100–199 status filter removed) — texts_test.go:188: the owner's own text landed as heard (3 rows)
  status: killed
- D12: an EXDATE list is read as one value (go-ical's Prop.DateTime), so none of its instants is excluded
  kill_test: tests/feeds/ical_test.go TestCalendarExdateList
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, each EXDATE property read as one value) — ical_test.go:75: gate@fixture came due at [2026-12-07T13:00:00Z 2026-12-08T13:00:00Z 2026-12-09T13:00:00Z 2026-12-10T13:00:00Z 2026-12-11T13:00:00Z 2026-12-12T13:00:00Z]; want [2026-12-07T13:00:00Z 2026-12-09T13:00:00Z 2026-12-12T13:00:00Z]
  status: killed
- D13: an override's RECURRENCE-ID does not take the master's instance out of its set, so a moved instance comes due twice and a cancelled one still comes due
  kill_test: tests/feeds/ical_test.go TestCalendarOverride
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, overrides not gathered per UID) — ical_test.go:108: lunch@fixture came due at [2026-12-07T18:00:00Z 2026-12-08T18:00:00Z 2026-12-08T21:00:00Z 2026-12-09T18:00:00Z 2026-12-10T18:00:00Z]; want [2026-12-07T18:00:00Z 2026-12-08T21:00:00Z 2026-12-10T18:00:00Z]
  status: killed
- D14: a time is read at the wrong instant: a TZID only the feed's VTIMEZONE defines is not resolved (time.LoadLocation alone), its 1601 observances expire under rrule-go's default UNTIL of DTSTART + 2^63 ns, or a local time a change skips or repeats is read otherwise than RFC 5545 3.3.5 says (Go's time.Date reads them by which side of UTC the zone is on)
  kill_test: tests/feeds/ical_test.go TestCalendarZones
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, the VTIMEZONE branch of zones.zone off) — ical_test.go:188: winter@fixture came due at []; want [2026-12-07T09:00:00Z]; (2026-12-01, the MAXYEAR UNTIL off) — ical_test.go:188: winter@fixture came due at [2026-12-07T08:00:00Z]; want [2026-12-07T09:00:00Z]; (2026-12-01, zone.at always reading in the offset after a change) — ical_test.go:190: gap@fixture came due at [2027-03-28T00:30:00Z]; want [2027-03-28T01:30:00Z]; (2026-12-01, commit e1fddf6's calendar.go, tz database zones read through time.Date) — ical_test.go:193: skipped-chicago@fixture came due at [2027-03-14T07:30:00Z]; want [2027-03-14T08:30:00Z]
  status: killed
- D15: the first sync collects the whole UID FETCH before landing any of it, so memory grows with the mailbox (tests/probes/imap: 168 MB of heap for 38.6 MB of mail)
  kill_test: tests/feeds/mail_test.go TestMailSyncStreams
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, FetchCommand.Collect in sync) — mail_test.go:120: the first message had not landed while the server held the rest of its answer
  status: killed
- D16: an account changed while the feed runs waits half the owner's usual time to answer before its first session, or the old account's cursor skips the new account's UIDs
  kill_test: tests/feeds/mail_test.go TestMailAccountChange
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, Run waiting retry after a kicked session) — mail_test.go:156: after connecting account 2: 1 mail rows; want 2; (2026-12-01, the cursor reset on UIDVALIDITY alone) — mail_test.go:156: after connecting account 2: 1 mail rows; want 2; (re-run 2026-12-02 on commit dc384f7's test, the same demon) — mail_test.go:180: same message false: after connecting account 2: 1 mail rows; want 2; mail_test.go:180: same message true: after connecting account 2: 1 mail rows; want 2
  status: killed
- D17: a recurrence set is read from its RRULE alone (go-ical's RecurrenceSet returns nothing without one), so RDATE instances never come due
  kill_test: tests/feeds/ical_test.go TestCalendarRdates
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, RDATEs left out of starts) — ical_test.go:183: pour@fixture came due at [2026-12-07T15:00:00Z]; want [2026-12-07T15:00:00Z 2026-12-09T15:00:00Z 2026-12-14T15:00:00Z 2026-12-16T15:00:00Z]
  status: killed
- D18: the token the link saved last is not the one Google holds once the stream stops, so the restarted link presents a token Google has replaced and is signed out: the stream's end reaches libgm's long poll before Disconnect does (libgm connected on the stream's own context) and libgm's loop goes round once more and refreshes after the link's last save (CI server run 46741707998, job 142996816466, amd64: texts_test.go:209: waited 30s: the text after the restart; locally 1 run in 40 under CPU load, the fake counting one refresh after the stream stopped and the new link logging the sign-out); or a refresh libgm has in flight or queued when the stream stops is saved by no one, since only the stream's loop saves
  kill_test: tests/feeds/texts_test.go TestTextsRefreshKept; tests/feeds/texts_test.go TestTextsRefreshInFlight
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, libgm connected on the stream's context and a 100 ms pause before Disconnect to fix the losing order) — texts_test.go:230: the stopped link refreshed its token 1 times on its way down; the same pause with libgm on its own context stays green (3 runs); (2026-12-02 05:33Z, the same demon on commit ac1f021) — texts_test.go:241: the stopped link refreshed its token 1 times on its way down; (2026-12-02 05:32Z, go test ./tests/feeds locally on commit ac1f021, the refreshed token saved in the stream's loop instead of libgm's handler) — texts_test.go:268: waited 30s: the token refreshed after the stop to be saved
  status: killed
- D19: a text that reaches the phone while the link is down (the server restarting) does not land, or reads back cost the phone more than what was missed: the link never reads back what it missed and it lands only if Google pushes it again; or the read-back's first bound is the server's clock, so a text the phone stamped behind the server's clock is never read back; or the bound stays where the stream began, so every BROWSER_ACTIVE (libgm asks for one after each long-poll gap and after 2 h 55 min without data) reads every conversation active since that start again
  kill_test: tests/feeds/texts_test.go TestTextsRestartCatchUp; tests/feeds/texts_test.go TestTextsRestartBeforeAnyText
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, the read-back on BROWSER_ACTIVE off) — texts_test.go:257: waited 30s: redeliver false: the texts sent while the link was down; (2026-12-02 05:37Z, on commit 66f12b8, the read-back listing but fetching nothing) — texts_test.go:294: waited 30s: redeliver false: the texts sent while the link was down; (2026-12-02 05:35Z, on commit 66f12b8, the first bound the server's clock, set as the texts cursor when it is empty) — texts_test.go:340: waited 30s: a text sent while the link was down, before any text landed; (2026-12-02 05:33Z, on commit ac1f021, the bound not moved past what a read-back covered) — texts_test.go:310: redeliver false: a BROWSER_ACTIVE with nothing new read 3 conversations back; (2026-12-02, go test ./tests/feeds locally on commit 3345b7a's read-back beside the stream, whose kill test now waits for the read-back it checks: the same demon) — texts_test.go:315: redeliver false: a BROWSER_ACTIVE with one conversation newer than its mark read 4 conversations back
  status: killed
- D20: the read-back builds its text apart from the stream's, so a text both pushed and read back lands twice, the second as an edit of the first
  kill_test: tests/feeds/texts_test.go TestTextsRestartCatchUp
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, the read-back's sender left as the participant id) — texts_test.go:268: redeliver false: a text read back lands under "plebian-heard 1\nsource text\nline p%2D+15550100 …"; (2026-12-02, the same demon, the redelivered half alone) — texts_test.go:264: redeliver true: 4 texts landed 6 times; (2026-12-02 05:36Z, the same demon on commit 66f12b8) — texts_test.go:314: redeliver false: 5 texts landed 6 times
  status: killed
- D21: a landing that fails mid-sync closes the go-imap client in line; Close waits for go-imap's reader, which waits for this consumer to take the next message, so the session never ends and no mail lands again (G163)
  kill_test: tests/feeds/mail_test.go TestMailLandingFailsMidSync
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, c.Close() in line for go c.Close(), 5 runs of 5) — mail_test.go:224: waited 10s: the feed's next session to land the rest; mail_test.go:44: the mail feed's Run did not return once stopped
  status: killed
- D22: a read off the landing path walks every row its source has landed: the Feeds cards' last landing as MAX(landed_at) of the source (landed_at is in no index), the calendar's restart read of its newest original by ORDER BY id DESC (a sort of every calendar row) (G179)
  kill_test: tests/feeds/flat_test.go TestFeedReadsFlat
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit 6f641b1's test, setup.go's Cards reading MAX(landed_at) for mail and calendar as at 32a2d0f) — flat_test.go:131: the Feeds cards took 6045 pages at 44530 rows a source, past 66.8 (30 at 122, times ln 44530 / ln 122); (the same, texts.go's Status reading MAX(landed_at) of text) — flat_test.go:131: the Feeds cards took 3013 pages at 44530 rows a source, past 49.0 (22 at 122, times ln 44530 / ln 122); (the same, calendar.go's restart read ORDER BY id DESC) — flat_test.go:131: the calendar's restart read took 3050 pages at 44530 rows a source, past 33.4 (15 at 122, times ln 44530 / ln 122); (re-run 2026-12-02 on commit b6c3864's test, newest() ordering by id) — flat_test.go:151: the Feeds cards took 9037 pages at 44530 rows a source, past 82.4 (37 at 122, times ln 44530 / ln 122); flat_test.go:151: the calendar's restart read took 3050 pages at 44530 rows a source, past 33.4 (15 at 122, times ln 44530 / ln 122)
  status: killed
- D23: a texts read-back that fails ends the stream, so live texts wait the feed's retry, half the owner's usual time to answer (G172); or the read-back runs in the stream's loop, so a phone that never answers it holds every pushed text until libgm gives up (60 s); or read-backs run one at a time, so the next BROWSER_ACTIVE's waits that long behind one the phone never answers
  kill_test: tests/feeds/texts_test.go TestTextsReadBackFails
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit 874e1da's test, commit cd18caa's messages.go: the read-back in the stream's loop, its error ending the stream) — texts_test.go:376: waited 30s: silent false: a text pushed while the read-back failed; texts_test.go:376: waited 30s: silent true: a text pushed while the read-back failed; (2026-12-02, the same test, the read-back in the stream's loop, its error logged and the stream kept) — texts_test.go:376: waited 30s: silent true: a text pushed while the read-back failed; (2026-12-02, the same test, read-backs one at a time behind a mutex, a BROWSER_ACTIVE during one starting the next once it ends) — texts_test.go:381: waited 30s: silent true: the next BROWSER_ACTIVE to land what the failed read-back missed
  status: killed
- D24: a mailbox the server rebuilds (a new UIDVALIDITY, its UIDs started over) lands every message again: the key carries UIDVALIDITY and UID (G162); or the check finds a message by its row alone, so one whose INTERNALDATE the rebuild moved lands again; or rows keyed by UID, landed before messages were keyed by their bytes, are not found
  kill_test: tests/feeds/mail_test.go TestMailRenumbered
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, commit 0554c0e's mail.go: the key account/INBOX/UIDVALIDITY/UID, no check) — mail_test.go:236: dates moved: a rebuilt mailbox of 3 messages and 1 new: 7 mail rows; want 4; mail_test.go:236: rows keyed by UID: a rebuilt mailbox of 3 messages and 1 new: 7 mail rows; want 4; (2026-12-02, the read of rows keyed by UID off) — mail_test.go:236: rows keyed by UID: a rebuilt mailbox of 3 messages and 1 new: 7 mail rows; want 4; (2026-12-02, the message looked up by its row's hash alone, its key by bytes unread) — mail_test.go:236: dates moved: a rebuilt mailbox of 3 messages and 1 new: 7 mail rows; want 4
  status: killed
- D25: an entry ends by exact time where RFC 5545 counts calendar days: an all-day entry with no end ends DTSTART + 24 h, a DURATION's days or weeks are 24 h each, an instance ends at its start plus the entry's exact span, so across a clock change an all-day entry or a P1D ends an hour off local midnight or its local time (G164)
  kill_test: tests/feeds/ical_test.go TestCalendarEnds
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, commit 6f641b1's calendar.go) — ical_test.go:307: allday@fixture spans [2027-03-14T05:00:00Z/2027-03-15T05:00:00Z entry 2027-03-14T05:00:00Z/2027-03-15T05:00:00Z]; want [2027-03-14T05:00:00Z/2027-03-15T04:00:00Z entry 2027-03-14T05:00:00Z/2027-03-15T04:00:00Z]; ical_test.go:307: p1d@fixture spans [2027-03-13T15:00:00Z/2027-03-14T15:00:00Z entry 2027-03-13T15:00:00Z/2027-03-14T15:00:00Z]; want [2027-03-13T15:00:00Z/2027-03-14T14:00:00Z entry 2027-03-13T15:00:00Z/2027-03-14T14:00:00Z]; and fall@, days@ and dates@ likewise (pt24h@ green, as it should); (2026-12-02, go test ./tests/feeds locally on commit b6c3864's test, nominal reading a DURATION's weeks as exact time) — ical_test.go:325: p1w@fixture spans [2027-03-10T15:00:00Z/2027-03-17T15:00:00Z entry 2027-03-10T15:00:00Z/2027-03-17T15:00:00Z]; want [2027-03-10T15:00:00Z/2027-03-17T14:00:00Z entry 2027-03-10T15:00:00Z/2027-03-17T14:00:00Z]
  status: killed
- D26: a mail landing's check for a message its account already landed walks every mail row: with source='mail' in the read by row hash, SQLite plans it on heard(source, tick), not heard(sha)
  kill_test: tests/feeds/flat_test.go TestMailLandingFlat
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally, source='mail' in the read by row hash) — flat_test.go:195: a mail landing took 2252 pages at 44530 rows a source, past 57.9 (26 at 122, times ln 44530 / ln 122)
  status: killed
- D27: overlapping read-backs move the texts cursor back: one the phone answers late, listing what it held when asked, finishes after a later one and sets the cursor to the older stamp it covered, so the next BROWSER_ACTIVE reads back again what the later one covered
  kill_test: tests/feeds/texts_test.go TestTextsReadBackOverlap
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit c17a1ba, the cursor moved by any read-back whose stamp differs, `!e.through.Equal(since)` for `e.through.After(since)`) — texts_test.go:425: the late read-back, which covered 2026-12-02T17:52:28.621Z, moved the cursor from 2026-12-02T17:52:28.724Z to 2026-12-02T17:52:28.621Z
  status: killed
- D28: an entry's calendar days are counted in the owner's zone, not the zone its start is read in, so an entry in a zone that changes its clocks on other dates than the owner's (London on 2027-03-28, New York on 2027-03-14) ends an hour off its local time
  kill_test: tests/feeds/ical_test.go TestCalendarEnds
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit b6c3864, endOf moving the start by days in America/New_York) — ical_test.go:325: london@fixture spans [2027-03-27T09:00:00Z/2027-03-28T09:00:00Z entry 2027-03-27T09:00:00Z/2027-03-28T09:00:00Z]; want [2027-03-27T09:00:00Z/2027-03-28T08:00:00Z entry 2027-03-27T09:00:00Z/2027-03-28T08:00:00Z]
  status: killed
- D29: a message both of the owner's accounts hold lands once, not once in each: its key names no account, or the read of rows keyed by UID finds the other account's row by the same row hash and original
  kill_test: tests/feeds/mail_test.go TestMailAccountChange
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit dc384f7, the read of rows keyed by UID with `length(?4)>0` for the account's prefix) — mail_test.go:180: same message true: after connecting account 2: 1 mail rows; want 2; (the same, the key INBOX/<sha256> with no account) — mail_test.go:180: same message true: after connecting account 2: 1 mail rows; want 2
  status: killed
- D30: the silence watch asks before a quiet passes the longest (once it reaches it, or sooner), or asks one quiet twice
  kill_test: tests/feeds/feeds_test.go TestSilenceFromHistory
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Watch.Run firing at last.Add(longest) without its millisecond) — feeds_test.go:202: history of 5m0s quiets: asked 1 times at a quiet as long as the longest; (firing at last.Add(longest/2)) — the same line; (a second Ask 80 ms after the first) — feeds_test.go:210: history of 5m0s quiets: asked 2 times
  status: killed
- D31: the texts card offers the live view's sign-in on a box without the browser, where its socket is answered 503 and the app's sign-in page comes and goes
  kill_test: tests/feeds/setup_test.go TestTextsCardSignIn
  negative_check: seen red (2026-12-04, go test ./tests/feeds locally, the card's sign_in always true) — setup_test.go:24: the browser on the box false: the texts card's sign_in is true
  status: killed
- D32: the server builds the texts card's sign_in from something other than its browser box (main.go's feeds.Setup), so the card says the sign-in can open on a box without the browser
  kill_test: app/test/seams/test_api_to_app_test.dart ("the texts card's sign_in is the box's browser: false on a root without one": the server under test on the root serve.sh lays, which has no browser)
  negative_check: seen red (2026-12-04, flutter test on the host against the server built from a whole copy of the tracked tree, main.go's SignIn: func() bool { return true }) — test_api_to_app_test.dart:77: Expected: <false> / Actual: <true>
  status: killed

## clauses
- [ADVISORY] origin: derived — libgm's long-poll reader (longpoll.go readLongPoll) parses each read, or reads it accumulates, as one JSON value; two payloads in one read never parse and the stream stalls until it times out. The link re-frames the stream one payload per read (server/feeds/messages.go payloads). Kill test: TestTextsBurst
- [ADVISORY] origin: derived — Google Messages stamps a message in microseconds (gmproto.Message.Timestamp; the bridge reads it with time.UnixMicro); a text lands at that stamp. Kill test: TestTextsLand
- [ADVISORY] origin: derived — only texts the owner receives land (status 100–199, as the bridge splits incoming from outgoing); the owner's own sends and tombstones do not. Kill test: TestTextsLand
- [ADVISORY] origin: derived — the link's session (libgm AuthData: request keys, refresh key, Tachyon token, devices, cookies) lives in the secrets file under `texts` and is rewritten on every token refresh. Kill test: TestTextsRefreshKept
- [ADVISORY] origin: derived — the link reads a sign-out as the bridge does (handlegmessages.go invalidateSessionIfCredentialError): the pairing gone (404), bad credentials, or the long poll answered 401; any other fatal long-poll error keeps the pairing and the feed tries again at half the owner's usual time to answer. Kill tests: TestTextsSignedOut, TestTextsStreamBackoff
- [ADVISORY] origin: derived — the link calls Changed only when its state changes; the feed is woken by a pairing's end or a sign-out, never by its own reconnect. Kill test: TestTextsStreamBackoff
- [ADVISORY] origin: derived — probe: libgm v0.2611.0 itself pairs, receives and sends against the fake at its HTTP boundary (tests/fixtures/texts TestLibgmPairReceiveSend); Google and the phone are checked at first run (tests/probes/texts/first_run_checklist.md)
- [ADVISORY] origin: derived — the calendar builds each recurrence set itself (RFC 5545 3.8.5): DTSTART, the RRULE expanded by rrule-go in wall time and placed by the event's zone, every value of every RDATE, less every value of every EXDATE and each instant an override's RECURRENCE-ID names, compared as instants; go-ical decodes the feed and rrule-go expands rules, and neither reads a time's zone. Kill tests: TestCalendarExdateList, TestCalendarOverride, TestCalendarRdates; probe: tests/probes/ical 7/7
- [ADVISORY] origin: derived — a TZID resolves through the tz database when it names a zone there, else through the feed's VTIMEZONE (observances expanded as far as asked); a time with no TZID, and a DATE, are the owner's. Every zone reads a local time one way (zone.at): a time a change skips or repeats is read in the offset before the change (3.3.5), never through time.Date, which reads them by the zone's side of UTC. A rule with no UNTIL runs to rrule-go's MAXYEAR, since rrule-go's own default stops 2^63 ns after DTSTART. Kill test: TestCalendarZones
- [ADVISORY] origin: derived — the link connects libgm on a context the stream's end does not cancel, so the stream ends libgm only through Disconnect, which retires the long poll's listen id before closing it: libgm's loop (longpoll.go doLongPoll) never goes round once more to refresh the token after the link's last save. A refreshed token is saved in libgm's event handler, by the goroutine that refreshed it (refreshAuthToken, client.go), so one in flight or queued at the stop is kept while the process lives. Kill tests: TestTextsRefreshKept, TestTextsRefreshInFlight
- [ADVISORY] origin: derived — each time the phone makes a session of the link the active one (BROWSER_ACTIVE: at each connect, and whenever libgm asks for updates after a long-poll gap or 2 h 55 min without data, longpoll.go), the link reads back the texts that reached the phone after the texts cursor, as the bridge resyncs (handlegmessages.go handleUserAlert, chatsync.go): ListConversations of 25 (the bridge's initial_chat_sync_count) and, for each conversation whose last text is newer, FetchMessages of 500 (bridgev2's max_catchup_messages), handed over oldest first; Google may not push again what it pushed while no session listened (libgm longpoll.go). The cursor is the phone's stamp the last read-back covered (the newest last-text stamp it listed, as SyncConversations advances its marker), moved only when a read-back succeeds; no server clock is compared with the phone's stamps; the first read-back lands nothing and only sets it. Kill tests: TestTextsRestartCatchUp, TestTextsRestartBeforeAnyText
- [ADVISORY] origin: derived — a pushed text and a read-back text are read by one function (messages.go text) into the same row bytes, so Lander, keying a text by conversation and message id, lands a text seen both ways once. Kill test: TestTextsRestartCatchUp
- [ADVISORY] origin: derived — a mail sync lands each message as go-imap hands it over (FetchCommand.Next), never Collect, so it holds one message however large the mailbox; go-imap reads no further until a literal is taken. Kill test: TestMailSyncStreams; probe: tests/probes/imap at two sizes
- [ADVISORY] origin: derived — a landing error mid-FETCH closes the go-imap client from another goroutine and then drains the command (Close waits for go-imap's reader, which waits for the consumer: imapclient client.go, fetch.go); the session ends and the feed tries again at its retry. Kill test: TestMailLandingFailsMidSync
- [ADVISORY] origin: derived — the mail cursor names the account (IMAP server and user), since UIDs are one account's own (RFC 3501 2.3.1.1); a Connect ends the running session in any phase and the next starts at once. Kill test: TestMailAccountChange
- [ADVISORY] origin: derived — a message's key is its account and its bytes' sha256, not its UID: a mailbox the server rebuilds (a new UIDVALIDITY, its UIDs started over) is read again from its first UID and lands nothing twice, whatever INTERNALDATE the rebuild gave it. A row keyed by mailbox, UIDVALIDITY and UID (landed before keys by bytes) is found as the same row (off heard(sha)) from the same original in the same account. A message two accounts hold lands once in each. Kill tests: TestMailRenumbered, TestMailAccountChange
- [ADVISORY] origin: derived — whether a mail's account already landed it is read off heard(source, ext) by its key and off heard(sha) by its row, a few pages however much mail has landed; the read by row names no source, since with one SQLite walks heard(source, tick). Kill test: TestMailLandingFlat
- [ADVISORY] origin: derived — the Feeds cards' last landing and the calendar's restart read (its newest original) are the source's newest tick off heard(source, tick): a few pages however much the source has landed. Kill test: TestFeedReadsFlat
- [ADVISORY] origin: derived — a texts read-back runs beside the stream, as the bridge's resync (handlegmessages.go: go syncMissedEvents): pushed texts land while it waits on the phone; one that fails leaves the stream up and the cursor where it was, and the next BROWSER_ACTIVE reads back from it. Read-backs may overlap; what each read comes back to the stream's loop, the only one that lands, and the cursor only moves on: a read-back the phone answers late leaves it where a later one put it. Kill tests: TestTextsReadBackFails, TestTextsReadBackOverlap
- [ADVISORY] origin: derived — an entry ends by calendar days in the zone its start is read in, not the owner's unless that is its zone (RFC 5545 3.6.1, 3.3.6): a DATE with no end lasts to the next local midnight; a DATE DTEND counts whole days on every instance, since a DATE has no time and no zone (3.3.4), so 3.8.5.3's "same exact duration" between two DATEs is days; a DURATION's days and weeks are calendar days and its time exact, both parts read by go-ical; a DATE-TIME DTEND is exact time; each instance ends by its own start (zone.at on its local time days on). Kill test: TestCalendarEnds
- [BINDING] origin: derived — the texts card of GET /v1/setup carries sign_in: whether the live view's sign-in can open, read from the browser box's Installed (the browser's programs on the box) when the card is read (API.md) (D31, D32) (kill_test: tests/feeds/setup_test.go TestTextsCardSignIn; app/test/seams/test_api_to_app_test.dart)

## open gaps
- G005 — calendar feed refresh delay
- G006 — unofficial texts protocol
- G015 — Google sign-in in the agent's browser
- G278 — the owner's time to answer is not fitted: the stop window, leads, the retry window and the feeds' pacing use the cold start's minute
