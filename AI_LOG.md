# AI_LOG

This file records how I used AI to build this project: the tools, the full transcripts, where the AI was wrong, what I wrote or changed myself, and how I checked the AI's work.

## 1. Tools used

| Tool | What I used it for |
|---|---|
| **Claude Code** (Anthropic, Claude Opus 5.5) in VS Code: build session | Writing the code, step by step, from prompts I wrote in my own words |
| **Claude Code**, a second, separate session: guide and reviewer | Planning each step, telling me what a good answer should look like, reviewing the code, running live tests, and explaining the code to me so I can defend it |

I used the two sessions on purpose. One wrote the code. The other checked that code independently, so I wasn't relying on the AI to grade its own work.

## 2. Full transcripts

| File | Session |
|---|---|
| [ai-logs/1-build-session.md](ai-logs/1-build-session.md) | Build session: the code was written here |
| [ai-logs/2-guide-and-review-session.md](ai-logs/2-guide-and-review-session.md) | Guide and review session: planning, checks, test runs, code explanations |

**How they were made:** exported directly from the session files Claude Code saves on my computer, not retyped or summarised.
- Every user and assistant message is **complete and unedited**.
- Every tool call (commands run, files written) is shown in full.
- Tool **results** longer than 3,000 characters are cut, and each cut is marked with the number of characters removed. Some outputs were large test logs or whole files.
- **Removed:** hidden system reminders that the tool adds (not part of the conversation), the model's private reasoning blocks, my email address, and one session cookie from a deleted test account.
- Both sessions ran long enough that Claude Code summarised older context to continue. Those summaries appear in the transcript exactly as they happened.

## 3. How I worked

I split the assignment into steps: 1 setup, 2 database schema, 3 auth, 4 complaints, 5 anonymous messenger, 6 Admin API, 7 frontend (7a base and login, 7b User, 7c Case Handler, 7d Admin), then review, README and this log.

For each step:
1. In the guide session I asked what the step needed and what could go wrong. It gave me a reference for what good code should do, plus tests and common mistakes. That's not code to copy.
2. **I wrote my own prompt, in my own words**, in the build session.
3. The guide session then reviewed the result and ran live tests against the running app. Anything that failed went back to the build session as a fix.

## 4. Where the AI was wrong

| # | What was wrong | How it was found | What happened |
|---|---|---|---|
| 1 | **Message polling design (Step 2).** The first schema used a global auto-increment message id for "give me messages after id N". Ids can commit out of order, so a client could skip a message forever. This was the guide session's design mistake. | Review in Step 5 | Fixed with migration `002_messaging_seq.sql`: a per-conversation `seq` handed out under a row lock. Tested with 20 concurrent sends: 23 messages, 23 distinct seqs, no gaps. |
| 2 | **Password length counted in bytes, not characters (Step 3).** `नमस्ते` (6 letters, 18 bytes) passed the "at least 8 characters" rule. | Code review | Changed to count characters, with a Devanagari test |
| 3 | **Chat could miss a message (7b, 7c).** In `usePolledChat.js`, sending a message moved the polling cursor past a message from the other side that hadn't been fetched yet. It only appeared after a reload. | A live race test in the browser (7b failed 25/26, 7c failed 27/28) | Only polls should move the cursor. See section 7 for its status. |
| 4 | **"Close conversation" button hidden.** The sticky message box covered the button on every screen size, so Case Handlers couldn't close chats. | I couldn't find the button. A browser check confirmed the Send box was on top of it. | Moved the button next to the Open/Closed badge, away from Send. Re-checked on desktop and phone sizes: 8/8 passed. |
| 5 | **The guide session's own test missed bug 4.** Its 7c test clicked the close button with code, so it passed even though no person could see the button. | Found while fixing bug 4 | A lesson: browser tests must check that a person can see and reach a control, not only that clicking it works |
| 6 | **The guide session's test scripts were wrong at first (Step 6).** The first backend end-to-end run showed 43 failures. They weren't app bugs: macOS bash 3.2 split the JSON bodies at commas, so the server correctly answered "invalid JSON body". Separately, 2 UI checks failed only because the test cut page text at 160 characters. | The failures made no sense against the code, so I questioned the test | Test scripts rewritten, then 62/62 backend checks and 20/20 UI checks passed. **Lesson: verify the test before trusting a red result.** |
| 7 | **The build AI skipped requested fixes.** The chat fix and the "PLACEHOLDER" comment removal were asked for twice and not done. | The guide session's re-check | Repeated the requests. I didn't assume a fix happened because the AI said it would. |
| 8 | **The build AI went beyond what I asked.** It built the Admin QR invites page during 7a (planned for 7d), and during 7c it changed the backend on its own to return `allowed_statuses`. | Review | I kept both after testing them (the `allowed_statuses` change is a real improvement: the screen only offers moves the server allows). I'm noting them because I didn't ask for them. |
| 9 | **QR codes showed `localhost`.** The QR is built from whatever address the Admin's browser is on, so on `localhost` it points a phone at itself. | The 7d review | Use the computer's network address for a phone demo. A warning on the page is listed in section 7. |

## 5. What I wrote or decided myself

- **Every prompt to the build session**, in my own words.
- **The design decisions**, after discussing options in the guide session:
  - complaints are **identified** (a PoSH inquiry legally needs a known complainant) while the chat is **pseudonymous**
  - a new code name for every conversation, so one person's chats can't be linked
  - Case Handlers see **dates only** in chats, never exact times, so they can't match a chat to when someone joined
  - **the Admin can never see complaints or chats**, not even counts
  - cookie sessions stored in Postgres, never refusing a late complaint (only flagging it under PoSH Section 9), and requiring a recorded reason before conciliation (Section 10)
- **Accepting or rejecting the AI's output** at every step, based on review and tests. That includes keeping the out-of-scope changes in section 4 only after they were tested.

Some changes were made directly by the guide session when I asked for them, for example the hidden close button fix (bug 4) and the password length fix (bug 2). These are visible in transcript 2.

## 6. How I verified the AI's code

- **Go tests** (`go test ./...`) and `go vet`: unit tests for the password rules, filing deadlines, the status flow, input checks, and **guard tests** that fail if the Case Handler chat code ever selects a user's identity or the Admin code ever reads complaints or chats. One database test (pseudonym clash retry) runs against a separate test database.
- **A backend end-to-end script against the running API, 62/62 passing.** It covered registration through QR (including 10 sign-ups at once on a 3-use invite: exactly 3 succeeded), role checks (403s), reading someone else's complaint (404), the two-Case-Handlers race (409), internal notes hidden from the complainant, no identity anywhere in the Case Handler chat responses, deactivation logging someone out at once, and logout.
- **Browser tests** driving headless Chrome through every screen for each role, including the two-Case-Handlers race on screen, the late-filing warning, text containing HTML shown safely as plain text, and the one-time password disappearing on reload. The 7b and 7c chat race tests are what found bug 3.
- **Server logs checked:** no message text, passwords or notes are logged.
- **Reading the code.** I had the guide session explain the whole backend file by file and the frontend's API calls, so I understand and can explain every part.

## 7. Known issues at the time of submission

- **The chat cursor bug (section 4, #3):** check the latest commit to see whether the fix landed before the deadline. If not, a message can show up only after a reload in one race case.
- There's no on-page warning yet when the QR is made from a `localhost` address.
- The chat is **pseudonymous, not fully anonymous**. Case Handlers can't see who you are, but the server records it so you can return to your chats. Day-only dates reduce timing correlation but can't remove it in a very small organisation.
- No login rate limiting, no email (temporary passwords are handed over by the Admin), and assigning cases to a specific Case Handler isn't built yet.
