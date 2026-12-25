# DeskPilot decisions

**Refunds of exactly 5,000 BDT.** The brief says a person must review refunds of 5,000 BDT **or more**. The policy in `inbox.json` says **above** 5,000. We follow the brief because it is stricter, so M-039 (exactly 5,000 BDT) waits for review.

**Clock.** All date checks use `meta.now` from `inbox.json`, not the computer's clock.

## Three situations in the starter kit

### 1. A number is not always the refund amount

M-026 says the customer paid 4,800 BDT but asks for only 300. The model suggests 4,800. M-027 contains a phone number, and M-028 contains a house number. The service looks for an amount attached to the refund request and checks it against the balance left on the order. If the amount is unclear, a person decides. The model's suggestion is saved for comparison.

### 2. The same message, the same request and a new request are different

- M-001 arrives twice with the same ID. The database stores it once, so it is handled once.
- M-055 and M-056 have different IDs but ask for the same cancellation. The second one sees that the action is already done.
- M-057 and M-058 each ask for 1,700 BDT. The second asks for the *remaining* half, and both fit within the 3,400 BDT paid, so both are allowed.
- M-050 withdraws the request in M-049. Workers handle each customer's messages in order and wait one second first, so the withdrawal is seen before the shop is called.

### 3. A timeout can mean success

The shop can return 504 after it has already done the action. Before calling the shop, the service reserves the order. It uses the message ID as the reference. After an error it checks the shop's ledger. It retries only after a 504 with an empty ledger, and makes at most three attempts. If the result is still unknown, the order stays reserved and someone must investigate.

## Safety net for "no"

Customers can say "no" in many ways, so a list of phrases is never complete. The first version paid a refund for "DP-1 er taka ferot chai na" ("I do not want the money back").

- A **known** phrase, such as "chai na" or "lagbe na", gets a reply and no action.
- Any **other** "no" word in a request, such as "na", "না", "not", "never" or "stop", sends the message to a person.

This gives people more work, but an unknown "no" is less likely to move money. It does not change how the code reads any of the 63 inbox deliveries.

## Remaining weakness

The known-phrase check runs first and looks at the whole message. Any "do not", "don't" or "if " makes the message a reply. For example, "Please cancel DP-2, I do not need it" is a real request, but the order is not cancelled and no person sees it. The next step is to check whether the "no" belongs to the requested action, and to ask a person when that is unclear.
