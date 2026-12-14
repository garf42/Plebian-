# First run on the owner's tailnet

The probe here drives tsnet against Tailscale's test control server, and A27 has the app's own node join a test tailnet on the emulator with no route from the OS to the box. What only the owner's tailnet and phone can show is below. Each line is pass/fail and carries an id.

- The owner never reads this file. The setup skill (`.claude/skills/setup/SKILL.md`) asks each item in conversation by its id and records the outcome on the box, in `first-run.jsonl` at the top of the owner's checkout (git-ignored).
- A `fail` reaches the build only as the owner sends it: the skill offers a new-issue link on the repository with the record filled in, which the owner opens signed in to GitHub. A `later` or a `fail` they keep stays on the box until a session in that checkout reads it.

1. `tailnet.expiry-off-box` Key expiry turned off for the box's device in the tailnet's admin console: Settings → Pair shows no **Box key expires** row (G303).
2. `tailnet.expiry-off-phone` The app joined the tailnet by itself (Settings → Pair: **Tailnet** `joined`, with **Control** empty for Tailscale or the box's Headscale URL), and key expiry turned off for its device: no **Phone key expires** row (G301, G303).
3. `tailnet.battery` A day with the Omi linked and the app's own node joined: the share of the battery Android's battery usage gives Plebian, recorded as a number with the hours it covers (G307).
