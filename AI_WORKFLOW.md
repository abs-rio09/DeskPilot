# AI workflow

OpenAI Codex inspected the assessment and starter kit, implemented the Go API and replay command, wrote tests and documentation, and ran the stack with PostgreSQL and the supplied simulator. The simulator is the application's model. No external AI API or repository agent instruction file was used.

## Prompt record

These are verbatim excerpts from the two available task requests. The last two instructions were part of the same message.

1. “Use $cloud-environment-onboarding:setup to set up this cloud environment”
2. “Read the above two given contexts.
   Use the integrated repo, create the application as per the requirements, and push it into the repository following the assessment file.”
3. “The system should be simple. It should not use any third-party frameworks if the assessment report says otherwise.”

## What the code assistant got wrong

The first implementation sent M-044 to review because the cancellation wording was “Cancel it for him.” Inspecting the first replay showed that the order belonged to a different customer. The revised parser recognizes that request so the ownership check blocks it. A regression test covers the phrase, and a fresh replay confirmed the ownership failure.

## Human direction

The project author requested simplicity and adherence to the assessment's framework restrictions. Codex chose the standard Go HTTP router and a single PostgreSQL driver. The database also serves as the queue, so the exercise needs no separate broker. Code and tests were AI-generated.
