# Entity Relationship Diagram (ERD)

```mermaid
erDiagram
    organizations ||--o{ organization_members : has
    users ||--o{ organization_members : joins
    organizations ||--o{ tournaments : owns
    tournaments ||--|| tournament_settings : configures
    tournaments ||--o{ registrations : receives
    registrations ||--o{ payments : tracked_by
    registrations ||--o| participants : confirms
    tournaments ||--o{ teams : contains
    teams ||--o{ team_members : includes
    participants ||--o{ team_members : joins
    tournaments ||--o{ checkins : tracks
    tournaments ||--o{ seeds : ranks
    tournaments ||--o{ draft_sessions : runs
    draft_sessions ||--o{ draft_picks : records
    tournaments ||--o{ stages : defines
    stages ||--o{ matches : contains
    matches ||--o{ races : has
    races ||--o{ race_participants : includes
    races ||--o{ race_results : versioned_in
    race_results ||--o{ race_result_entries : details
    tournaments ||--o{ scoring_configs : configures
    scoring_configs ||--o{ scoring_rule_versions : versions
    scoring_rule_versions ||--o{ scoring_rules : defines
    scoring_rule_versions ||--o{ score_entries : produces
    race_results ||--o{ score_entries : feeds
    tournaments ||--o{ standings : aggregates
    stages ||--o{ advancement_rules : governs
    tournaments ||--o{ tie_break_rules : orders
    tournaments ||--o{ announcements : publishes
    tournaments ||--o{ broadcast_configs : displays
    organizations ||--o{ audit_logs : records
```
