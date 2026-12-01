# First run with Google Messages

The build drives the texts link (libgm v0.2611.0, in process) against a fake Google Messages at libgm's own HTTP boundary (`tests/fixtures/texts`): the sign-in page and its cookies, Messages for web's config, SignInGaia, RegisterRefresh, SendMessage, AckMessages and the ReceiveMessages long poll, with the phone's half of the pairing handshake. What only Google and the owner's phone can show is below. Each line is pass/fail; a failure goes to `build/gaps.md` with what was seen.

1. On the phone, Google Messages → profile picture → Device pairing is on for the Google account the owner will sign in with.
2. App: Settings → Feeds → Texts → the check circle beside **Google** (Connect texts). The live view opens on Google's account chooser in Plebian's browser. Google accepts the sign-in there (G015: Google refuses browsers that provide automation; if it says the browser may not be secure, this line fails and step 9 is the path).
3. After the sign-in the view closes by itself within a few seconds of Messages for web's page, and the Texts row shows **Emoji** and one emoji. A view that stays open past that page means Google no longer sets one of the cookies AG-04 names (the row stays `signing in`).
4. The phone shows a pairing request offering emojis; the one the app shows is among them. Tapping it: the Texts row reads `connected`. Tapping another: `wrong emoji`.
5. Someone texts the owner: within a minute a heard row lands on the day page under the contact's name (or the number), at the time the phone stamped it.
6. Several texts in a few seconds (a group chat burst): all land.
7. The owner texts from the phone: nothing lands. Ask the agent to reply to a text; it drafts; after the owner's word the recipient gets it once, exactly as drafted.
8. Airplane mode on the phone for ten minutes while a text arrives, then off: it lands, at the time the phone stamped it.
9. If step 2 failed: sign into messages.google.com in a private window on a computer, copy a request to messages.google.com/web/config as cURL from the developer tools (or its Cookie header), paste it into **Cookies** in the Texts row and tap its check circle (Save texts); steps 4–8 then hold.
10. Restart the server (`sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user restart plebian.service`): the link comes back without pairing again; the row shows its last landing.
11. A day later (past the session token's lifetime): texts still land (the refreshed token was kept).
12. On the phone, Device pairing → remove Plebian's browser: the Texts row reads `signed out`; once the quiet outruns the longest texts have had, the agent asks about it in Tasks.
