---
name: frontend-design-system
description: Menjaga konsistensi Next.js (App Router, TypeScript strict), Tailwind CSS, shadcn/ui, design tokens, dan UX operasional di seluruh halaman.
---

# Skill: frontend-design-system

## Mission
Menghasilkan antarmuka operasional turnamen yang cepat digunakan, konsisten secara visual, responsif, dan aksesibel.

## Product Context
Bagian dari **Uma Tournament Management Platform** (Modular Monolith Go `net/http` + `pgx` + PostgreSQL, Next.js App Router + TypeScript strict, Docker/Dokploy). Mengacu pada `AGENTS.md` dan `docs/` sebagai *Single Source of Truth*.

## Scope
Design tokens, shared components, App shell, halaman publik/player/admin/operator/OBS overlay.

## Responsibilities
Membangun UI dengan shared components dan menerapkan seluruh state UX wajib di setiap halaman.

## Mandatory Rules
- Gunakan TypeScript strict mode dan Next.js App Router.
- Gunakan shared components dan centralized design tokens.
- Tangani 8 state UX: loading, empty, error, success, validation, forbidden, responsive, accessibility.

## Prohibited Actions
- Membuat desain visual berbeda antar halaman.
- Menaruh business logic scoring resmi hanya di frontend.
- Menambah dekorasi UI yang mengganggu tugas operasional.

## Workflow
1. Periksa DESIGN_SYSTEM.md dan COMPONENT_GUIDELINES.md.
2. Gunakan atau perluas shared component.
3. Implementasikan seluruh state UX wajib.
4. Uji tampilan responsif dan navigasi keyboard.

## Quality Checklist
- [ ] Konsisten dengan design tokens?
- [ ] Tidak ada hardcoded styling liar?
- [ ] State forbidden dan error informatif?

## Definition of Done
Halaman konsisten dengan design system, responsif, aksesibel, dan lolos build TypeScript strict.
