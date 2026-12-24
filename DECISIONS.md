# DeskPilot decisions

The fixture clock is `meta.now`. All zone-free times use the same clock. The brief requires approval **at** 5,000 BDT, while the JSON says **above** 5,000. The stricter boundary wins. M-039 waits for review.

## 1. A number is not necessarily the refund

M-026 mentions paying 4,800 BDT but asks for only 300. The model proposed 4,800. M-027 includes a phone number and M-028 includes a street number. The service looks for an amount attached to the refund request, checks the available balance and keeps the original suggestion for comparison. An explicit request for the balance on DP-1245 yields 800 BDT. An unclear amount goes to review.

## 2. Delivery, intent and action have different identities

M-001 arrives twice with the same ID. A unique key makes the second delivery a read. M-055 and M-056 have different IDs but ask for the same cancellation. The second sees the first completion. M-057 and M-058 each ask for 1,700 BDT, but the latter explicitly asks for the remaining half. Both fit within 3,400. Workers serialize each customer's queue and recheck the order under lock. A one-second delay also lets the API see M-050 withdrawing M-049 before execution.

## 3. A timeout can mean success

The shop can return 504 after recording the action. The API commits a reservation before calling the shop and uses the message ID as its reference. It checks the ledger for a matching action, order and amount. Only a completed simulator 504 and a valid empty ledger permit a bounded retry. A disconnected request may still be running. An unresolved result keeps the order reserved and requires investigation.

## Remaining weakness

Intent rules cover a limited set of English, Bangla and Banglish expressions. A new idiom or a subtle negation could still be misclassified. Before real use, collect reviewed examples by language and test those cases against each rule change.
