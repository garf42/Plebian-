# node: n.feeds

spec: PL-07 (texts, silence watch); AG-06 (the texts link, silence watch, health); constitution src.texts

## assume
[BINDING] origin: specified
- in: src.texts — the Google Messages linked-device protocol, read only; the Google session cookies the owner pastes (SID, HSID, SSID, APISID, SAPISID on google.com; OSID on messages.google.com)
- in: n.store — the blob store, addressed by sha256: messages as received go there and nowhere else

## guarantee
[BINDING] origin: specified
- out: texts the owner receives, as received (raw bytes kept), each with sender and wall time, handed to the underlay; the texts card's status; questions from the silence watch and the texts link's re-pair
- the texts link is read only: it holds no send path, no tool the agent holds reaches it, and the owner's own sent texts never land
- the texts link pairs from the cookies the owner pastes plus an emoji the owner taps on the phone; the app shows the emoji
- once the link is unpaired and saved cookies exist, it re-pairs from the saved cookies and the phone's id (G304); the emoji reaches the owner once as a question code raises, which arrives as the phone's notification
- cookies Google refuses, or a re-pair the library refuses, give the texts card one status naming the reason and the owner one notification; the silence watch stays the backstop
- every failure reason the library gives reaches the texts card as a status
- each landing feed's silence watch (the Omi, texts) opens one question when a quiet runs longer than the longest quiet that feed has ever had; no other source is watched, and rows another source landed stay where they are
- the Feeds cards and health list only the feeds that land

## oracle
type: relational
risk: semantic
fixtures: a fake Google Messages at libgm's own HTTP boundary — config, SignInGaia (with a switch refusing the cookies), RegisterRefresh, AckMessages, a re-pair from saved cookies and the phone's id (with a switch refusing it), an outgoing message injected into the stream, the ReceiveMessages long poll, and the phone's half of the UKEY2 pairing, its answers to ListConversations and ListMessages, and BROWSER_ACTIVE to a session that asks for its updates or on request, with a switch for Google not handing a later long poll what it pushed while none was open, one that holds token refreshes, one that fails the phone's next ListConversations, answering what libgm cannot read or nothing, one that holds the phone's answers to its next ListConversations, each listing the conversations as they stood when asked, and a text the phone keeps but pushes to no session (`tests/fixtures/texts`)

## metamorphic relations
[BINDING] origin: specified
- MR-2: re-serve an unchanged feed ⇒ nothing lands

## demons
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
- D22: a read off the landing path walks every row its source has landed: the Feeds cards' last landing as MAX(landed_at) of the source (landed_at is in no index), the calendar's restart read of its newest original by ORDER BY id DESC (a sort of every calendar row) (G179)
  kill_test: tests/feeds/flat_test.go TestFeedReadsFlat
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit 6f641b1's test, setup.go's Cards reading MAX(landed_at) for mail and calendar as at 32a2d0f) — flat_test.go:131: the Feeds cards took 6045 pages at 44530 rows a source, past 66.8 (30 at 122, times ln 44530 / ln 122); (the same, texts.go's Status reading MAX(landed_at) of text) — flat_test.go:131: the Feeds cards took 3013 pages at 44530 rows a source, past 49.0 (22 at 122, times ln 44530 / ln 122); (the same, calendar.go's restart read ORDER BY id DESC) — flat_test.go:131: the calendar's restart read took 3050 pages at 44530 rows a source, past 33.4 (15 at 122, times ln 44530 / ln 122); (re-run 2026-12-02 on commit b6c3864's test, newest() ordering by id) — flat_test.go:151: the Feeds cards took 9037 pages at 44530 rows a source, past 82.4 (37 at 122, times ln 44530 / ln 122); flat_test.go:151: the calendar's restart read took 3050 pages at 44530 rows a source, past 33.4 (15 at 122, times ln 44530 / ln 122)
  status: killed
- D23: a texts read-back that fails ends the stream, so live texts wait the feed's retry, half the owner's usual time to answer (G172); or the read-back runs in the stream's loop, so a phone that never answers it holds every pushed text until libgm gives up (60 s); or read-backs run one at a time, so the next BROWSER_ACTIVE's waits that long behind one the phone never answers
  kill_test: tests/feeds/texts_test.go TestTextsReadBackFails
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit 874e1da's test, commit cd18caa's messages.go: the read-back in the stream's loop, its error ending the stream) — texts_test.go:376: waited 30s: silent false: a text pushed while the read-back failed; texts_test.go:376: waited 30s: silent true: a text pushed while the read-back failed; (2026-12-02, the same test, the read-back in the stream's loop, its error logged and the stream kept) — texts_test.go:376: waited 30s: silent true: a text pushed while the read-back failed; (2026-12-02, the same test, read-backs one at a time behind a mutex, a BROWSER_ACTIVE during one starting the next once it ends) — texts_test.go:381: waited 30s: silent true: the next BROWSER_ACTIVE to land what the failed read-back missed
  status: killed
- D27: overlapping read-backs move the texts cursor back: one the phone answers late, listing what it held when asked, finishes after a later one and sets the cursor to the older stamp it covered, so the next BROWSER_ACTIVE reads back again what the later one covered
  kill_test: tests/feeds/texts_test.go TestTextsReadBackOverlap
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit c17a1ba, the cursor moved by any read-back whose stamp differs, `!e.through.Equal(since)` for `e.through.After(since)`) — texts_test.go:425: the late read-back, which covered 2026-12-02T17:52:28.621Z, moved the cursor from 2026-12-02T17:52:28.724Z to 2026-12-02T17:52:28.621Z
  status: killed
- D30: the silence watch asks before a quiet passes the longest (once it reaches it, or sooner), or asks one quiet twice
  kill_test: tests/feeds/feeds_test.go TestSilenceFromHistory
  negative_check: seen red (2026-12-03, wf/r8k-sleeps, Watch.Run firing at last.Add(longest) without its millisecond) — feeds_test.go:202: history of 5m0s quiets: asked 1 times at a quiet as long as the longest; (firing at last.Add(longest/2)) — the same line; (a second Ask 80 ms after the first) — feeds_test.go:210: history of 5m0s quiets: asked 2 times
  status: killed
- D33: the link keeps a send path (libgm SendMessage reachable from a route, a tool or a draft), so a text goes out from the box
  kill_test: tests/feeds/texts_test.go TestTextsReadOnly
  negative_check: pending
  status: open
- D34: an unpaired link with saved cookies waits for the owner to paste cookies again, so texts stop until the owner opens a browser
  kill_test: tests/feeds/texts_test.go TestTextsRepairFromSavedCookies
  negative_check: pending
  status: open
- D35: the re-pair pairs a new phone id or drops the saved one (relogin instead of libgm's CopyForRepair), so a re-pair fails once the old pairing is gone or lands under another phone
  kill_test: tests/feeds/texts_test.go TestTextsRepairKeepsPhone
  negative_check: pending
  status: open
- D36: the re-pair's emoji is raised on every retry, or never reaches the owner, so the owner gets a notification per attempt or none
  kill_test: tests/feeds/texts_test.go TestTextsRepairAsksOnce
  negative_check: pending
  status: open
- D37: cookies Google refuses are retried at every retry with a notification each time, or leave the card reading connected
  kill_test: tests/feeds/texts_test.go TestTextsDeadCookiesToldOnce
  negative_check: pending
  status: open
- D38: a failure the library names reaches the card as a generic status, so a failed link does not name its cause
  kill_test: tests/feeds/texts_test.go TestTextsFailureReasonOnCard
  negative_check: pending
  status: open
- D39: the Feeds cards list a source that lands nothing (mail, calendar), so a card reads a last landing that never moves
  kill_test: tests/feeds/setup_test.go TestCardsTextsOnly
  negative_check: pending
  status: open
- D40: the silence watch watches a source that lands nothing (mail, calendar), so it asks the owner about a quiet nothing can end
  kill_test: tests/feeds/feeds_test.go TestSilenceWatchesLandingFeedsOnly
  negative_check: pending
  status: open

## clauses
- [ADVISORY] origin: derived — libgm's long-poll reader (longpoll.go readLongPoll) parses each read, or reads it accumulates, as one JSON value; two payloads in one read never parse and the stream stalls until it times out. The link re-frames the stream one payload per read (server/feeds/messages.go payloads). Kill test: TestTextsBurst
- [ADVISORY] origin: derived — Google Messages stamps a message in microseconds (gmproto.Message.Timestamp; the bridge reads it with time.UnixMicro); a text lands at that stamp. Kill test: TestTextsLand
- [ADVISORY] origin: derived — only texts the owner receives land (status 100–199, as the bridge splits incoming from outgoing); the owner's own sends and tombstones do not. Kill test: TestTextsLand
- [ADVISORY] origin: derived — the link's session (libgm AuthData: request keys, refresh key, Tachyon token, devices, cookies) lives in the secrets file under `texts` and is rewritten on every token refresh. Kill test: TestTextsRefreshKept
- [ADVISORY] origin: derived — the link reads a sign-out as the bridge does (handlegmessages.go invalidateSessionIfCredentialError): the pairing gone (404), bad credentials, or the long poll answered 401; any other fatal long-poll error keeps the pairing and the feed tries again at half the owner's usual time to answer. Kill tests: TestTextsSignedOut, TestTextsStreamBackoff
- [ADVISORY] origin: derived — the link calls Changed only when its state changes; the feed is woken by a pairing's end or a sign-out, never by its own reconnect. Kill test: TestTextsStreamBackoff
- [ADVISORY] origin: derived — probe: libgm v0.2611.0 itself pairs and receives against the fake at its HTTP boundary (tests/fixtures/texts TestLibgmPairReceiveSend); Google and the phone are checked at first run (tests/probes/texts/first_run_checklist.md)
- [ADVISORY] origin: derived — the link connects libgm on a context the stream's end does not cancel, so the stream ends libgm only through Disconnect, which retires the long poll's listen id before closing it: libgm's loop (longpoll.go doLongPoll) never goes round once more to refresh the token after the link's last save. A refreshed token is saved in libgm's event handler, by the goroutine that refreshed it (refreshAuthToken, client.go), so one in flight or queued at the stop is kept while the process lives. Kill tests: TestTextsRefreshKept, TestTextsRefreshInFlight
- [ADVISORY] origin: derived — each time the phone makes a session of the link the active one (BROWSER_ACTIVE: at each connect, and whenever libgm asks for updates after a long-poll gap or 2 h 55 min without data, longpoll.go), the link reads back the texts that reached the phone after the texts cursor, as the bridge resyncs (handlegmessages.go handleUserAlert, chatsync.go): ListConversations of 25 (the bridge's initial_chat_sync_count) and, for each conversation whose last text is newer, FetchMessages of 500 (bridgev2's max_catchup_messages), handed over oldest first; Google may not push again what it pushed while no session listened (libgm longpoll.go). The cursor is the phone's stamp the last read-back covered (the newest last-text stamp it listed, as SyncConversations advances its marker), moved only when a read-back succeeds; no server clock is compared with the phone's stamps; the first read-back lands nothing and only sets it. Kill tests: TestTextsRestartCatchUp, TestTextsRestartBeforeAnyText
- [ADVISORY] origin: derived — a pushed text and a read-back text are read by one function (messages.go text) into the same row bytes, so Lander, keying a text by conversation and message id, lands a text seen both ways once. Kill test: TestTextsRestartCatchUp
- [ADVISORY] origin: derived — the Feeds cards' last landing is the source's newest tick off heard(source, tick): a few pages however much the source has landed. Kill test: TestFeedReadsFlat
- [ADVISORY] origin: derived — a texts read-back runs beside the stream, as the bridge's resync (handlegmessages.go: go syncMissedEvents): pushed texts land while it waits on the phone; one that fails leaves the stream up and the cursor where it was, and the next BROWSER_ACTIVE reads back from it. Read-backs may overlap; what each read comes back to the stream's loop, the only one that lands, and the cursor only moves on: a read-back the phone answers late leaves it where a later one put it. Kill tests: TestTextsReadBackFails, TestTextsReadBackOverlap

## open gaps
- G006 — unofficial texts protocol
- G304 — texts connect by pasted cookies and reconnect by re-pairing from the saved cookies
- G278 — the owner's time to answer is not fitted: the stop window, leads, the retry window and the feeds' pacing use the cold start's minute
