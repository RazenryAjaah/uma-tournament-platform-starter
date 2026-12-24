# RBAC Permission Matrix

| Capability | Platform Admin | Org Owner | Org Admin | Tourn Admin | Organizer | Finance | Race Op | Result Verifier | Player | Spectator |
|---|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|
| Platform settings | Y | - | - | - | - | - | - | - | - | - |
| Org & member manage | Y | Y | Scoped | - | - | - | - | - | - | - |
| Tournament config | Y | Y | Y | Y | - | - | - | - | - | - |
| Manage reg/team/draft | Y | Y | Y | Y | Y | - | - | - | Own | - |
| Verify payment | Y | Y | - | - | - | Y | - | - | - | - |
| Manage assigned race | Y | Y | Y | Y | Y | - | Y | - | - | - |
| Submit race result | Y | Y | Y | Y | - | - | Y | - | - | - |
| Verify race result | Y | Y | Y | Y | - | - | **NO*** | Y | - | - |
| Correct verified result | Y | Y | - | Scoped | - | - | - | Scoped | - | - |
| Modify locked scoring | Y | Y | - | Elevated | - | - | - | - | - | - |
| View public data/overlay | Y | Y | Y | Y | Y | Y | Y | Y | Y | Y |

`*` **Separation of Duties:** Secara default, pengguna dilarang memverifikasi hasil yang disubmit sendiri.
