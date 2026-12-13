# First run with Google Messages

The build drives the texts link (prefab go.mau.fi/mautrix-gmessages/pkg/libgm v0.2611.0, in process) against a fake Google Messages at libgm's own HTTP boundary (`tests/fixtures/texts`): a signed-in session's cookies, Messages for web's config, SignInGaia, RegisterRefresh, SendMessage, AckMessages and the ReceiveMessages long poll, with the phone's half of the pairing handshake and its answers to ListConversations and ListMessages. What only Google and the owner's phone can show is below. Each line is pass/fail and carries an id.

- The owner never reads this file. The setup skill (`.claude/skills/setup/SKILL.md`) asks each item in conversation by its id and records the outcome on the box, in `first-run.jsonl` at the top of the owner's checkout (git-ignored).
- A `fail` reaches the build only as the owner sends it: the skill offers a new-issue link on the repository with the record filled in, which the owner opens signed in to GitHub. A `later` or a `fail` they keep stays on the box until a session in that checkout reads it.

1. `texts.device-pairing` On the phone, Google Messages → profile picture → Device pairing is on for the Google account the owner will sign in with.
2. `texts.cookies` Sign into messages.google.com in a private window on a computer, copy a request to messages.google.com/web/config as cURL from the developer tools (or its Cookie header), paste it into **Cookies** in the Texts row and tap its check circle (Save texts): the Texts row shows **Emoji** and one emoji (G304).
3. `texts.emoji` The phone shows a pairing request offering emojis; the one the app shows is among them. Tapping it: the Texts row reads `connected`. Tapping another: `wrong emoji`.
4. `texts.lands` Someone texts the owner: within a minute a heard row lands on the day page under the contact's name (or the number), at the time the phone stamped it.
5. `texts.burst` Several texts in a few seconds (a group chat burst): all land.
6. `texts.reply` The owner texts from the phone: nothing lands. Ask the agent to reply to a text; it drafts; after the owner's word the recipient gets it once, exactly as drafted.
7. `texts.airplane` Airplane mode on the phone for ten minutes while a text arrives, then off: it lands, at the time the phone stamped it.
8. `texts.restart` Stop the server (`sudo runuser -u plebian -- env XDG_RUNTIME_DIR=/run/user/$(id -u plebian) systemctl --user stop plebian.service`), have someone text the owner, then start it (the same command with `start`): the link comes back without pairing again, the text sent while it was stopped lands once at the time the phone stamped it, and the row shows its last landing.
9. `texts.refresh` A day later (past the session token's lifetime): texts still land (the refreshed token was kept).
10. `texts.signed-out` On the phone, Device pairing → remove Plebian's browser: the Texts row reads `signed out`; once the quiet outruns the longest texts have had, the agent asks about it in Tasks.
