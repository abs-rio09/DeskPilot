# AI workflow

## Tools and what they did

- **OpenAI Codex** wrote the original Go code, tests and documents. It worked without an agent instruction file.
- **Claude** then reviewed the code against the brief, taught it to me step by step, guided the fix below and drafted these documents. Its instructions are in [CLAUDE.md](CLAUDE.md).
- **On the last day, I asked Claude to do the final steps**: check the replay, update the README, add these documents, run the tests, make the last commits and draft my recording script.
- The supplied simulator is the only AI model that the application calls.

## Three useful prompts, copied as I wrote them

**1. To Codex, to build the project** (two excerpts from one message)

> Use the integrated repo, create the application as per the requirements, and push it into the repository following the assessment file.

> The system should be simple. It should not use any third-party frameworks if the assessment report says otherwise.

**2. To Claude, to continue from the existing code**

> github to connect asei .  so eto kahini keno . claude code er maddome kaj gula ke aro easy kore new.  ami ekhon ki ki korbo kivabe korbo step by step dekhaiye dew. kaj ta keno korlam kivabe korlam . sundor moto gusaiye korlam kina . structure way te etao important.  give small step how to start , why to start etc . bole bole ekta ekta kore kaj ta complete kori.

**3. To Claude, when its steps were too big**

> Ei je again big step first te bolsilam na small step dite . simple and small amra ei kajtake onk choto choto step e bag korbo and small step complete one by one then fully implement this project lastly I should create a video for this . this very important . If I don't understand this properly . then how I create video for this how to explain it . so now I should go ahead simple and small step  . one by one. \

## What the AI got wrong, and how it was noticed

The Codex code paid a refund for "DP-1 er taka ferot chai na", which means "I do not want the money back". Its list of "no" phrases had "lagbe na" but not "chai na". Every test and the full inbox replay still passed.

Claude's review found this by trying wordings that are not in the inbox. I reproduced it with a new test, which failed with a 4,800 BDT refund. After I added "chai na" to the list, the test passed.

## What I decided

Other ways to say "no" could still get through. Claude gave me two options: only add more phrases, or also send any unknown "no" word to a person. Claude recommended the second option, and I chose it.

**Why I chose it:** "No" means the customer does not agree with the AI, so the message should go to a human for review.

Claude supplied the code for the tests and the `hasNoWord` function, and a `sed` command that connects it. I typed them into the project and ran the tests before and after the change.
