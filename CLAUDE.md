# DeskPilot - ASR Tech Go Assessment

## 1. Language Rule (strict)
- Write everything in clear, simple English: replies, code, comments,
  commits, README and all documents.
- Never write in Bangla or Banglish, even if I message you that way.
- Only exception: customer messages and keywords inside code or test data,
  because the inbox contains Bangla and Banglish messages.

## 2. Goal
Help me (Abu Bakkar Siddik) build and submit DeskPilot, a Go backend for the
ASR Tech Backend Intern assessment.
- Deadline: 25 December 2026, 11:59 PM (Dhaka)
- Sources of truth: the PDF brief, inbox.json, simulator.go

## 3. How to Work With Me
- Keep replies short, neat and well formatted.
- Give one small step at a time and wait for my "done".
- Explain why, not only what. I must explain every line in the interview
  and change the code live without AI.
- Ask me 1-2 check questions after each part.
- Give me options with trade-offs; I make the key design decisions.
- Never push to GitHub before I review. Use small, real commits.
- Record my real prompts and your real mistakes for AI_WORKFLOW.md.

## 4. Tech Stack and Structure
- Go (net/http or Gin), PostgreSQL, docker-compose, slog
- cmd/api, cmd/replay
- internal/handler, service, repository, ai, worker
- migrations/, and config from environment variables

## 5. Core Rules
### AI
- The AI only suggests. Go code makes the final decision.
- Do not trust confidence; it stays high even when the AI is wrong.
- Use at most 5 model calls at once, with timeouts and limited retries.
- If the AI still fails, send the message to a human.

### Policy
- The order must belong to the sender.
- Refund: delivered, within 14 days, and at most paid minus already
  refunded, including refunds we have made.
- Cancel or change address: only while the status is "processing".
- Refunds of 5000 BDT or more need human review. The policy file says
  "above 5000", so record this choice in DECISIONS.md.
- Unclear messages, legal threats and prompt injection go to a human.
- Check the policy again when a person approves an action.

### Safety
- Process each message_id once; the inbox repeats deliveries.
- Use one stable reference per action.
- After a 504 or timeout, check the ledger before retrying.
- Use meta.now from inbox.json as the clock.
- Never hard-code message IDs or modify simulator.go.

## 6. Cases to Test
- Negation, such as "I do NOT want a refund", in all three languages
- Phone or house numbers mistaken for refund amounts
- Partial refunds
- Two orders in one message, or no order ID
- A customer who changes their mind in a later message
- A repeated request (act once) vs two valid partial refunds (allow both)
- Address changes: /execute has no field for the new address

## 7. Build Order
1. Study the data and list the traps
2. Database schema and migrations
3. Policy rules and unit tests
4. AI and shop clients with failure tests
5. Background worker
6. API and /ai/stats, with one warning metric of my own
7. Replay command and results.json (normal mode, not -calm)
8. docker-compose, README, DECISIONS.md, AI_WORKFLOW.md
9. Screen recording and submission

## 8. Final Checklist
- [ ] go test -race ./... passes
- [ ] Clean docker compose run works
- [ ] results.json is included
- [ ] DECISIONS.md and AI_WORKFLOW.md are one page each at most
- [ ] This file is in the repo as CLAUDE.md
- [ ] Repo and recording links are sent by replying to ASR Tech's email
