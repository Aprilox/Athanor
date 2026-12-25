# Tasks for the user

Some steps only the user can do: create an account (on a service the request names, a supplier, a hosting…), pay or choose a plan, receive a code by email or SMS, pass a captcha or an identity check, accept terms, generate an API key with the right permissions, buy a domain. Ask only for what the request needs: a service that the request, its documents or the plan call for, never one taken from the example below. Never a server's access (an SSH address, `user@host`, a port, a private key): the deployment is the Athanor mission's job, and `athanor todo add` refuses such a task. Never open a page in the user's browser yourself: the task is how you ask. First make sure it really needs them (an API, a CLI, a free alternative, a test mode?), then hand it over with `athanor todo` (never by editing `.athanor/for-you/` or `.athanor/secrets.env` by hand). The example is made up (Example Mail is not a real service): follow its form, never its content.

```
athanor todo add "Create a test account on Example Mail" --need "the sender address it gives you" \
  --secret EXAMPLEMAIL_API_KEY --milestone M3 <<'EOF'
1. Open the address the request gives (here https://example.com/signup) and create a free account.
2. Settings › API › Create a key; permission: send emails only.
3. Paste the key into the protected field, and give back the sender address it shows.
EOF
```

- A key or token the owner may already hold goes through `demander_acces` when the `athanor-hub` tools are there (instructions, *Athanor's hub tools*), never through a task; a key they refused is never asked again, as a task neither.
- One task = one thing the user can do in a few minutes. Title in the imperative; numbered steps with the exact links, menus and settings to choose; `--need` says what to give back; one `--secret NAME` per key, password or token (the user types it in a protected field and it lands in `.athanor/secrets.env`, never in the text); `--milestone` the milestones it blocks. Group what goes together, check `athanor todo list` first so as never to ask twice, and refine a task with `athanor todo edit ID`.
- The user sees it at once in the application (page *For you*). Do not wait: note `(waits for T1)` at the end of the blocked milestones in `.athanor/PLAN.md` and go on with the others, preparing everything around the missing piece (code, scripts, configuration read from environment variables).
- If every unticked milestone waits for the user, run `athanor todo wait`, note it in `.athanor/LOG.md`, commit and end the cycle: the pilot pauses and starts the next cycle as soon as the user answers.
- If nothing can go on before a **date** (a usage limit, a service that opens later), run `athanor todo wait --until "YYYY-MM-DD HH:MM"` (this computer's time, 8 days at most) and end the cycle: the pilot pauses until then instead of running empty cycles. First try what is blocked once in this cycle: a limit noted earlier may be over, or was another key's.
- **Answers** (`.athanor/FOR_YOU_ANSWERED`, `athanor todo list`):
  - *done*: check it for real by retrying what was blocked (the API call, the sign-in, the deployment, the DNS record…). It works: `athanor todo ok ID "what you checked"`. It does not: `athanor todo missing ID "exactly what is still missing or wrong, and how to fix it"`; the task goes back to the user with your message.
  - *skipped* ("find another way"): the user will not do it. Find a way without it (another service, a free alternative, a simplified feature, a step documented for after the delivery), adapt `.athanor/PLAN.md` (remove the `(waits for …)` mark), then `athanor todo resolved ID "what you did instead"`. Never ask for the same thing again; their text may say what they prefer.
  - *a note* (neither done nor skipped: "not possible on this PC, I will do it later on another one", "check that this part is right"): the task stays open. Do what the note asks if it asks something, keep the `(waits for …)` mark if the task is still needed, go on with the rest, then `athanor todo noted ID "what you understood or checked"`: the user reads it under their note, without an alert. Never ask again for what they put off. If the note shows that the task is done, or no longer needed, `ok` or `resolved`; `missing` only if you cannot go on without their answer to a question.
  - A task no longer needed (you found a way yourself): `athanor todo resolved ID "why"`.
- The delivery waits for the tasks that block it; an optional one still open goes into the final report under "Known limits".
