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
- the texts link pairs from the cookies the owner pastes (a JSON object, a cookie extension's JSON export, a Cookie header or a cURL command, each value URL-decoded; a paste missing any of SID, HSID, OSID, SSID, APISID, SAPISID is refused naming them) plus an emoji the owner taps on the phone; the texts card carries the emoji while its status is `emoji`
- a pairing saved takes the link over: the stream of the pairing it replaces stops before the new one is saved, and nothing that stream saves afterwards (its last save, a token it refreshed, a drop it read) is written over it
- with saved cookies, the link re-pairs from them and the phone's id (G304) once when Google ends the pairing (a 404 at connect or on a ping, RevokePairData, GaiaLoggedOut), once at the server's start when it is unpaired, and when `POST /v1/setup/texts` carries no cookies (none named, or the app's field sent empty); the emoji reaches the owner once as a question code raises, which arrives as the phone's notification; the feed's own re-pair gives way to a pairing the owner started that still waits on its tap; a re-pair refused for any reason but the cookies is told once, says the cookies are kept, and is not tried again by itself
- cookies Google refuses (bad credentials, the long poll answered 401, a config naming no account; in a stream or in a re-pair) are dropped from the saved session and the pairing is kept: the card reads `cookies ended`, through a restart, the owner gets one notification, and nothing tries those cookies again; the silence watch stays the backstop
- every failure reason the library gives reaches the texts card as a status: the card's status is one of its fixed words (`not connected`, `emoji`, `connected`, `last landing <time>`, `cookies ended`) or the library's own words by one rule (Google's message, else an HTTP error's text, else the innermost error's; cut at its first sentence, its trailing full stop dropped, lower-case; an event's or alert's name as its words); a state the library reports while the stream is up shows until its recovery event clears it, and a ping that fails once is not shown
- a pairing the link refuses before the emoji (pasted cookies Google refuses; saved cookies Google has ended, at a re-pair the owner asks for) answers `POST /v1/setup/texts` with 400 and the card's words for the reason; a refusal after the emoji (a wrong tap, the phone's wait ending) reaches the card alone
- each landing feed's silence watch (the Omi, texts) opens one question when a quiet runs longer than the longest quiet that feed has ever had; no other source is watched, and rows another source landed stay where they are
- the Feeds cards and health list only the feeds that land
- a stream that ends for any reason but the pairing ended or the cookies refused keeps both and is tried again after the owner's time to answer, the window the models' retry already keeps (AG-02), read from the store's fitted history and the cold start's minute until it holds a fit (G278); no factor of it is taken

## oracle
type: relational
risk: semantic
fixtures: a fake Google Messages at libgm's own HTTP boundary — config, SignInGaia (with a switch refusing the cookies), RegisterRefresh, AckMessages, a re-pair from saved cookies and the phone's id (with a switch refusing it), an outgoing message injected into the stream, the Google session the cookies came from ended (cookies_end; sign_out with web), the phone replaced on the account, the pairing revoked from the phone (RevokePairData) or forgotten by Google (404s), the phone's wait for the tap timing out, GET_UPDATES failed with 400, a user alert, a long poll answered with a status, the ReceiveMessages long poll, and the phone's half of the UKEY2 pairing, its answers to ListConversations and ListMessages, and BROWSER_ACTIVE to a session that asks for its updates or on request, with a switch for Google not handing a later long poll what it pushed while none was open, one that holds token refreshes, one that fails the phone's next ListConversations, answering what libgm cannot read or nothing, one that holds the phone's answers to its next ListConversations, each listing the conversations as they stood when asked, and a text the phone keeps but pushes to no session (`tests/fixtures/texts`)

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
- D8: Google answering the long poll 401 is not read as the cookies refused, so the link stays paired-looking and the card reads connected while no text can land
  kill_test: tests/feeds/texts_test.go TestTextsSignedOut
  negative_check: seen red (2026-12-01, a polling 401 not read as a sign-out) — texts_test.go:243: waited 30s: /control/poll: the link to unpair; with the test restored as a polling-401 case reading cookies ended (2026-12-13, local go test, cookiesRefused without its polling-401 clause) — texts_test.go:644: waited 30s: /control/poll: the card to read cookies ended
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
  negative_check: seen red (2026-12-01, go test ./tests/feeds locally, the 100–199 status filter removed) — texts_test.go:188: the owner's own text landed as heard (3 rows); seen red again (2026-12-13, local go test, the owner's own outgoing texts landed, with the fixture injecting one now that the link sends nothing) — texts_test.go:221: the owner's own text landed as heard (4 rows)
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
- D22: a read off the landing path walks every row its source has landed: the Feeds cards' last landing as MAX(landed_at) of the source (landed_at is in no index) (G179)
  kill_test: tests/feeds/flat_test.go TestFeedReadsFlat
  negative_check: seen red (2026-12-02, go test ./tests/feeds locally on commit 6f641b1's test, texts.go's Status reading MAX(landed_at) of text) — flat_test.go:131: the Feeds cards took 3013 pages at 44530 rows a source, past 49.0 (22 at 122, times ln 44530 / ln 122); (re-run 2026-12-02 on commit b6c3864's test, newest() ordering by id) — flat_test.go:151: the Feeds cards took 9037 pages at 44530 rows a source, past 82.4 (37 at 122, times ln 44530 / ln 122)
  status: killed
- D23: a texts read-back that fails ends the stream, so live texts wait the feed's retry, the owner's time to answer (G278); or the read-back runs in the stream's loop, so a phone that never answers it holds every pushed text until libgm gives up (60 s); or read-backs run one at a time, so the next BROWSER_ACTIVE's waits that long behind one the phone never answers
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
- D33: the link keeps a send path (libgm SendMessage reachable from a route, a tool or a draft), so a text goes out from the box; or the check of it reads no file that holds the link, and passes on nothing
  kill_test: tests/feeds/texts_test.go TestTextsReadOnly
  negative_check: seen red (2026-12-13, local go test, `_, _ = cli.SendMessage(ctx, nil)` added before ListConversations in server/feeds/messages.go) — texts_test.go:692: ../../server/feeds/messages.go:704:9: the link uses libgm's SendMessage; (the check's scan root set to ../../server/api) — texts_test.go:891: the check read []: not the link
  status: killed
- D34: an unpaired link with saved cookies waits for the owner to paste cookies again (no re-pair when Google ends the pairing, none at the server's start, none when the owner asks with no cookies), so texts stop until the owner opens a browser
  kill_test: tests/feeds/texts_test.go TestTextsRepairFromSavedCookies, TestTextsRepairAgain
  negative_check: seen red (2026-12-13, local go test, Run's errUnpaired case not calling repair) — texts_test.go:528: waited 30s: the re-pair's emoji on the card and the phone; (Run not re-pairing at start) — texts_test.go:729: waited 30s: the re-pair's emoji on the card and the phone; (Pair with no cookies returning errNoCookies) — texts_test.go:720: the owner's re-pair: 400 "missing cookies: SID, HSID, OSID, SSID, APISID, SAPISID"; (2026-12-14, local go test, the handler reading the app's empty field `{"cookies":""}` as cookies given) — texts_test.go:736: the owner's re-pair: 400 "missing cookies: SID, HSID, OSID, SSID, APISID, SAPISID"
  status: killed
- D35: the re-pair pairs a new phone id or drops the saved one (relogin instead of libgm's CopyForRepair), so a re-pair fails once the old pairing is gone or lands under another phone
  kill_test: tests/feeds/texts_test.go TestTextsRepairKeepsPhone
  negative_check: seen red (2026-12-13, local go test, Repair passing NewAuthData with the saved cookies only, no DestPhoneID, instead of CopyForRepair) — texts_test.go:556: waited 30s: the re-pair's refusal
  status: killed
- D36: the re-pair's emoji is raised on every retry, or never reaches the owner, so the owner gets a notification per attempt or none
  kill_test: tests/feeds/texts_test.go TestTextsRepairAsksOnce
  negative_check: seen red (2026-12-13, local go test, Run's unpaired branch calling repair and also waiting on the retry timer) — texts_test.go:580: waited 30s: the refusal on the card
  status: killed
- D37: cookies Google refuses are retried at every retry with a notification each time, or leave the card reading connected
  kill_test: tests/feeds/texts_test.go TestTextsDeadCookiesToldOnce
  negative_check: seen red (2026-12-13, local go test, endCookies' ad.SetCookies(nil) removed; seen again by the independent review in a copy of the tree, the feed hot-looping) — texts_test.go:606: waited 30s: /control/cookies_end: the owner told
  status: killed
- D38: a failure the library names reaches the card as a generic status, so a failed link does not name its cause
  kill_test: tests/feeds/texts_test.go TestTextsFailureReasonOnCard
  negative_check: seen red (2026-12-13, local go test, why() returning "failed" for any error; seen again by the independent review in a copy of the tree) — texts_test.go:632: refused cookies: status "failed"
  status: killed
- D39: the Feeds cards list a source that lands nothing (mail, calendar), so a card reads a last landing that never moves
  kill_test: tests/feeds/setup_test.go TestCardsTextsOnly
  negative_check: seen red (2026-12-14, local go test, Setup.Cards adding a mail and a calendar card before the texts card, each `last landing <its newest>`, v0.1.3's form) — setup_test.go:40: the Feeds cards are ["mail" "calendar" "texts"], want the texts card alone; the other (Setup.Cards adding a card for each feeds row other than texts and omi) — setup_test.go:40: the Feeds cards are ["texts" "calendar" "mail"], want the texts card alone
  status: killed
- D40: the silence watch watches a source that lands nothing (mail, calendar), so it asks the owner about a quiet nothing can end
  kill_test: tests/feeds/feeds_test.go TestSilenceWatchesLandingFeedsOnly (a Watch made for each of mail, calendar and texts); the structure that puts the demon in a unit test's reach: watch.Watch.Run returns at once for a feed outside watch.Landing, and Run is the one place a watch asks about a quiet, so the guard covers every watch main.go makes
  negative_check: seen red (2026-12-14, local go test, Run without its watch.Landing guard) — feeds_test.go:163: asked map[calendar:1 mail:1 texts:1], returned map[]: want only the texts watch asking, once; the other (watch.Landing holding mail and calendar) — the same line
  status: killed
- D41: a pairing the owner makes while a stream runs is overwritten by that stream's stale session (its last save, unpair, cookies ended, a token it refreshed), so the owner's new pairing is lost and the card asks for cookies the owner just pasted
  kill_test: tests/feeds/texts_test.go TestTextsPairWhileStreaming
  negative_check: seen red (2026-12-13, local go test, the stopStream calls removed from the pairing's finish and the generation checks removed from save and amend: the code before the repair) — texts_test.go:776: waited 30s: text b to land
  status: killed
- D42: the feed's own re-pair cancels a pairing the owner started that still waits on its tap
  kill_test: tests/feeds/texts_test.go TestTextsRepairYieldsToOwner
  negative_check: seen red (2026-12-13, local go test, both of start's checks that give the feed's re-pair way removed) — texts_test.go:754: waited 30s: the phone to derive 🏈
  status: killed
- D43: Google's revoke pair event or a 404 at connect leaves the link paired-looking and never re-pairs
  kill_test: tests/feeds/texts_test.go TestTextsUnpairedByGoogle
  negative_check: seen red (2026-12-13, local go test) — the revoke subtest, RevokePairData dropped from the unpair case: texts_test.go:804: waited 30s: the re-pair's emoji on the card and the phone; the gone subtest, ended's 404 case removed: texts_test.go:804: waited 30s: the re-pair's emoji on the card and the phone
  status: killed
- D44: a single failed ping (the PingFailed libgm raises when SetActiveSession fails at connect, which it never clears) holds the card on an error while texts land
  kill_test: tests/feeds/texts_test.go TestTextsOneFailedPingNotShown
  negative_check: seen red (2026-12-13, local go test, the ErrorCount > 1 condition replaced by true) — texts_test.go:836: after one failed ping the card reads "unexpected http 400"
  status: killed
- D45: the card shows `pairing` while the handshake runs, a word that is not among its status words, so the app meets a status it was never given
  kill_test: tests/feeds/texts_test.go TestTextsPairOnShownEmoji
  negative_check: seen red (2026-12-13, local go test, m.set("pairing", "") restored at the top of start) — texts_test.go:195: the card moved through ["pairing" "emoji" "connected"]
  status: killed
- D46: unpair or cookies ended writes the running client's AuthData while libgm's long-poll goroutine reads it (a data race; a token refreshed after the clear is written back into the cleared session)
  kill_test: go test -race of tests/feeds/texts_test.go TestTextsDeadCookiesToldOnce
  negative_check: seen red (2026-12-13, local go test -race, unpair calling cli.AuthData.ClearPairing() on the running client: the code before the repair; the review saw it in 2 of 4 runs) — WARNING: DATA RACE ... refreshAuthToken client.go:528 vs ClearPairing client.go:78 via unpair; testing.go:1867: race detected during execution of test; the repaired code ran clean under -race over two runs of every TestTexts test. No CI job runs it under -race: libgm v0.2611.0 races with itself whenever a stream stops (G346), which the detector reports in some runs of any test that stops one (2026-12-14, go test -race -run '^TestTexts' ./tests/feeds at 38fb4b2, three local runs: one clean in 157.8 s, two failed; the report kept is TestTextsOneFailedPingNotShown's, Disconnect's closeLongPolling writing Client.disconnecting at longpoll.go:741 against readLongPoll's write at longpoll.go:616, and names no AuthData), so a -race step would fail the gate for the library's race, not this demon's
  status: killed
- D47: `POST /v1/setup/texts` takes a paste missing a cookie the sign-in requires on to Google, which refuses it with no word of which, or answers a refused pairing with the library's raw error (a sentence and a URL) instead of the card's words
  kill_test: tests/feeds/texts_test.go TestTextsSetupNamesMissingCookies
  negative_check: seen red (2026-12-13, local go test, the missing-cookies check disabled) — texts_test.go:715: cookies without OSID: 400 "failed to prepare gaia pairing: HTTP 401: 16: Request had invalid authentication credentials...; (the 400 answering err.Error() instead of why(err)) — texts_test.go:918: refused cookies: 400 "failed to prepare gaia pairing: HTTP 401: 16: Request had invalid authentication credentials..."; the card reads "request had invalid authentication credentials"; (2026-12-14, local go test, errCookiesEnded worded "the cookies ended") — texts_test.go:940: a re-pair over ended cookies: 400 "the cookies ended"; the card reads "cookies ended"
  status: killed
- D48: the pasted cookies are read in one form only, so a cookie extension's JSON export (an array of name and value) gives no cookies, or a URL-encoded value is sent as pasted
  kill_test: tests/feeds/texts_test.go TestCookieMap
  negative_check: seen red (2026-12-13, local go test, url.PathUnescape's result ignored) — texts_test.go:768: "SID=a; HSID=%62; NID=x" → map[HSID:%62 SID:a]; (cookieJSON's array branch disabled) — texts_test.go:973: [{"name":"SID","value":"a","domain":".google.com"},...] → map[]
  status: killed

## clauses
- [ADVISORY] origin: derived — libgm's long-poll reader (longpoll.go readLongPoll) parses each read, or reads it accumulates, as one JSON value; two payloads in one read never parse and the stream stalls until it times out. The link re-frames the stream one payload per read (server/feeds/messages.go payloads). Kill test: TestTextsBurst
- [ADVISORY] origin: derived — Google Messages stamps a message in microseconds (gmproto.Message.Timestamp; the bridge reads it with time.UnixMicro); a text lands at that stamp. Kill test: TestTextsLand
- [ADVISORY] origin: derived — only texts the owner receives land (status 100–199, as the bridge splits incoming from outgoing); the owner's own sends and tombstones do not. Kill test: TestTextsLand
- [ADVISORY] origin: derived — the link's session (libgm AuthData: request keys, refresh key, Tachyon token, devices, cookies) lives in the secrets file under `texts` and is rewritten on every token refresh. Kill test: TestTextsRefreshKept
- [ADVISORY] origin: derived — the link reads Google's answers as the bridge does (handlegmessages.go invalidateSessionIfCredentialError): the pairing gone (a 404 at connect or on a ping, RevokePairData, GaiaLoggedOut) drops the pairing, keeps the cookies and re-pairs; bad credentials, a polling 401 or a config with no email drop the cookies and keep the pairing (the card reads cookies ended); any other fatal long-poll error keeps both and is retried after the owner's time to answer. Kill tests: TestTextsSignedOut, TestTextsUnpairedByGoogle, TestTextsDeadCookiesToldOnce, TestTextsStreamBackoff
- [ADVISORY] origin: derived — a pairing that finishes takes the link over, as bridgev2's NewLogin disconnects the existing client before the new login replaces it (userlogin.go): it stops the running stream and waits for it before its session is saved; a generation of the saved session, moved on under the save lock by every pairing saved and every drop of the pairing or the cookies, lets a stream save only while the generation it started from holds; unpair and cookies ended change the saved session, never the running client's AuthData, which libgm's goroutines still read. Kill tests: TestTextsPairWhileStreaming, TestTextsRepairYieldsToOwner; go test -race TestTextsDeadCookiesToldOnce (D46, no CI job)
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
- G328 — one re-pair per drop and one at start, a refused re-pair told once and not retried
- G329 — a re-pair's dead cookies dropped (a divergence from mautrix-gmessages)
- G330 — the texts card's wording rule, and a failed ping shown only from the second
- G278 — the owner's time to answer is not fitted: the stop window, leads, the retry window and the feeds' pacing use the cold start's minute
- G346 — libgm's own data race between Disconnect and its long poll
