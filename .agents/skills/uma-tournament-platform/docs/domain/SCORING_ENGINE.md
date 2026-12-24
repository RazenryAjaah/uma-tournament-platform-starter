# Scoring Engine — Critical Domain

## Pipeline
`Tournament → Stage → Match → Race → Versioned Verified Result → Scoring Engine → Score Entries → Standings → Advancement`

## Baseline Formula (Configurable)
- **Race Points:** `Placement Points + Bonus Points + Participation Points - Penalties`
- **Player Points:** `Σ Verified Race Points`
- **Team Points:** Agregasi dari poin anggota tim (`all_members` default, atau `top_n`).

## Versioning & Locking
- Konfigurasi scoring disimpan pada `scoring_configs`, `scoring_rule_versions`, dan `scoring_rules`.
- Saat kompetisi dimulai (`in_progress`), `scoring_rule_version` aktif **dikunci**.
- Perubahan pasca-start wajib melalui: elevated permission, mandatory reason, audit record, versi rule baru (versi lama tetap disimpan), dan recalculation.

## Determinism & Idempotency
- Input yang sama dengan `scoring_rule_version` yang sama **harus selalu** menghasilkan output identik.
- Constraint unik `(race_result_version_id, participant_id, scoring_rule_version_id)` mencegah `score_entries` duplikat saat recalculation berulang.
- Hasil unverified tidak pernah masuk ke `score_entries` resmi.
