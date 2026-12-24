# Tournament Lifecycle & State Machines

## 23 Tahap Utama
1. Tournament Setup → 2. Tournament Configuration → 3. Tournament Publication → 4. Registration Open → 5. Registration Closed → 6. Payment Verification → 7. Participant Confirmation → 8. Team Formation → 9. Check-in → 10. Seeding → 11. Draft → 12. Competition Preparation → 13. Competition In Progress → 14. Match Operations → 15. Race Operations → 16. Result Submission → 17. Result Verification → 18. Scoring Calculation → 19. Standings Update → 20. Advancement → 21. Tournament Completion → 22. Final Reporting → 23. Tournament Archive.

## 11 State Machines Independen
Dilarang menyatukan seluruh lifecycle ke satu kolom status turnamen.

1. **Tournament State:** `draft → configured → published → registration_open → registration_closed → check_in → seeding → draft_phase → ready → in_progress → completed → archived`
2. **Registration State:** `pending → awaiting_payment → payment_submitted → confirmed | rejected | cancelled | withdrawn`
3. **Payment State:** `unpaid → proof_submitted → under_review → approved | rejected | refunded`
4. **Participant State:** `registered → confirmed → checked_in → active → eliminated | disqualified | withdrawn`
5. **Team State:** `forming → complete → locked → disqualified | disbanded`
6. **Draft State:** `scheduled → open → in_progress → paused → completed | cancelled`
7. **Stage State:** `pending → ready → in_progress → completed`
8. **Match State:** `scheduled → ready → in_progress → awaiting_verification → completed | cancelled`
9. **Race State:** `scheduled → ready → in_progress → result_submitted → verified | disputed | cancelled`
10. **Result State (versioned):** `draft → submitted → superseded`
11. **Verification State:** `pending → approved | rejected | correction_requested`

## Aturan Transisi Umum
Setiap transisi wajib memvalidasi: (1) state asal sah, (2) permission & scope aktor, (3) precondition bisnis (misalnya kuota/payment/check-in), (4) eksekusi dalam transaksi DB, (5) pencatatan `audit_logs`, dan (6) publikasi event WebSocket pasca-commit.
