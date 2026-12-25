"use client";

import { useMemo, useState } from "react";
import type { ChangeEvent, FormEvent } from "react";
import {
  CheckCircle2Icon,
  DownloadIcon,
  Edit3Icon,
  FileSpreadsheetIcon,
  SearchIcon,
  Trash2Icon,
  UploadIcon,
  UserPlusIcon,
  XCircleIcon,
} from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { ConfirmActionDialog } from "@/components/ui/confirm-dialog";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  adminCreatePlayer,
  adminDeleteRegistration,
  adminUpdateRegistration,
  bulkImportPlayersCSV,
  checkInParticipant,
  confirmTournamentRegistration,
  getExportPlayersCSVUrl,
  getExportPlayersXLSXUrl,
  getImportPlayersTemplateUrl,
  rejectTournamentRegistration,
  updateParticipant,
  type PlayerImportReport,
  type RegistrationRecord,
  type Tournament,
} from "@/lib/api/tournaments";

export interface PlayerRecordsManagerProps {
  orgId: string;
  tournament: Tournament;
  registrations: RegistrationRecord[];
  canOperate: boolean;
  busyKey: string | null;
  runAction: (key: string, fn: () => Promise<string>) => Promise<void>;
}

const STATUS_FILTER_LABELS: Record<string, string> = {
  all: "All Statuses",
  confirmed: "Confirmed",
  awaiting_payment: "Awaiting Payment",
  payment_submitted: "Payment Submitted",
  pending: "Pending",
  rejected: "Rejected",
  withdrawn: "Withdrawn",
};

export function PlayerRecordsManager({
  orgId,
  tournament,
  registrations,
  canOperate,
  busyKey,
  runAction,
}: PlayerRecordsManagerProps) {
  const [search, setSearch] = useState("");
  const [statusFilter, setStatusFilter] = useState("all");
  const [showAddForm, setShowAddForm] = useState(false);
  const [showImportPanel, setShowImportPanel] = useState(false);

  // Add Player manually state
  const [newName, setNewName] = useState("");
  const [newUmaId, setNewUmaId] = useState("");
  const [newEmail, setNewEmail] = useState("");
  const [newDiscordId, setNewDiscordId] = useState("");
  const [newDiscordUser, setNewDiscordUser] = useState("");
  const [newTeam, setNewTeam] = useState("");
  const [newSeed, setNewSeed] = useState("");
  const [newNotes, setNewNotes] = useState("");
  const [newAutoConfirm, setNewAutoConfirm] = useState(
    tournament.registration_type === "free",
  );

  // Edit Player inline card state
  const [editingReg, setEditingReg] = useState<RegistrationRecord | null>(null);
  const [edName, setEdName] = useState("");
  const [edUmaId, setEdUmaId] = useState("");
  const [edDiscordId, setEdDiscordId] = useState("");
  const [edDiscordUser, setEdDiscordUser] = useState("");
  const [edTeam, setEdTeam] = useState("");
  const [edSeed, setEdSeed] = useState("");
  const [edNotes, setEdNotes] = useState("");

  // Bulk CSV Import state
  const [csvText, setCsvText] = useState("");
  const [importMode, setImportMode] = useState<"upsert" | "insert_only">("upsert");
  const [importAutoConfirm, setImportAutoConfirm] = useState(
    tournament.registration_type === "free",
  );
  const [importReport, setImportReport] = useState<PlayerImportReport | null>(
    null,
  );

  // Confirm Dialog state
  const [confirmModal, setConfirmModal] = useState<{
    key: string;
    title: string;
    description: string;
    confirmLabel: string;
    variant: "default" | "destructive" | "warning";
    requireReason?: boolean;
    reasonPlaceholder?: string;
    action: (reason: string) => Promise<string>;
  } | null>(null);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return registrations.filter((reg) => {
      if (statusFilter !== "all" && reg.status !== statusFilter) return false;
      if (!q) return true;
      return (
        reg.entry_display_name.toLowerCase().includes(q) ||
        (reg.username ?? "").toLowerCase().includes(q) ||
        (reg.uma_id ?? "").toLowerCase().includes(q) ||
        (reg.discord_id ?? "").toLowerCase().includes(q) ||
        (reg.discord_username ?? "").toLowerCase().includes(q) ||
        (reg.team_name ?? "").toLowerCase().includes(q) ||
        (reg.email ?? "").toLowerCase().includes(q)
      );
    });
  }, [registrations, search, statusFilter]);

  function openEdit(reg: RegistrationRecord) {
    setEditingReg(reg);
    setEdName(reg.entry_display_name);
    setEdUmaId(reg.uma_id ?? "");
    setEdDiscordId(reg.discord_id ?? "");
    setEdDiscordUser(reg.discord_username ?? "");
    setEdTeam(reg.team_name ?? "");
    setEdSeed(
      reg.participant?.seed_number ? String(reg.participant.seed_number) : "",
    );
    setEdNotes(reg.admin_notes ?? "");
  }

  function handleCSVFileUpload(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") {
        setCsvText(reader.result);
      }
    };
    reader.readAsText(file, "utf-8");
  }

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <CardTitle>Player Directory, Registration &amp; Full CRUD</CardTitle>
              <CardDescription>
                Manage all free &amp; paid player records, ID Uma, Discord ID,
                seeds, check-in, bulk CSV import, and Excel-ready CSV export.
              </CardDescription>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {canOperate ? (
                <>
                  <Button
                    size="sm"
                    onClick={() => {
                      setShowAddForm((v) => !v);
                      setShowImportPanel(false);
                    }}
                  >
                    <UserPlusIcon data-icon="inline-start" aria-hidden="true" />
                    Add Player
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      setShowImportPanel((v) => !v);
                      setShowAddForm(false);
                    }}
                  >
                    <UploadIcon data-icon="inline-start" aria-hidden="true" />
                    Import CSV
                  </Button>
                </>
              ) : null}
              <Button
                size="sm"
                render={
                  <a
                    href={getExportPlayersXLSXUrl(orgId, tournament.id)}
                    target="_blank"
                    rel="noopener noreferrer"
                  />
                }
              >
                <FileSpreadsheetIcon data-icon="inline-start" aria-hidden="true" />
                Export Excel (.xlsx)
              </Button>
              <Button
                variant="outline"
                size="sm"
                render={
                  <a
                    href={getExportPlayersCSVUrl(orgId, tournament.id)}
                    target="_blank"
                    rel="noopener noreferrer"
                  />
                }
              >
                <DownloadIcon data-icon="inline-start" aria-hidden="true" />
                Export CSV
              </Button>
            </div>
          </div>
        </CardHeader>

        <CardContent className="flex flex-col gap-4">
          {/* Manual Add Player Form */}
          {showAddForm && canOperate ? (
            <form
              onSubmit={(e: FormEvent<HTMLFormElement>) => {
                e.preventDefault();
                void runAction("admin-add-player", async () => {
                  await adminCreatePlayer(orgId, tournament.id, {
                    entry_display_name: newName,
                    uma_id: newUmaId,
                    email: newEmail,
                    discord_id: newDiscordId,
                    discord_username: newDiscordUser,
                    team_name: newTeam,
                    admin_notes: newNotes,
                    seed_number: newSeed ? Number(newSeed) : undefined,
                    auto_confirm: newAutoConfirm,
                  });
                  setNewName("");
                  setNewUmaId("");
                  setNewEmail("");
                  setNewDiscordId("");
                  setNewDiscordUser("");
                  setNewTeam("");
                  setNewSeed("");
                  setNewNotes("");
                  setShowAddForm(false);
                  return `Player "${newName}" added to tournament records.`;
                });
              }}
              className="flex flex-col gap-4 rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4"
            >
              <div className="flex items-center justify-between">
                <span className="text-sm font-semibold text-emerald-300">
                  Add Player Record Manually
                </span>
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  onClick={() => setShowAddForm(false)}
                >
                  Close
                </Button>
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <Field>
                  <FieldLabel htmlFor="ap-name">Display Name *</FieldLabel>
                  <Input
                    id="ap-name"
                    required
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    placeholder="Special Week"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-uma">ID Uma</FieldLabel>
                  <Input
                    id="ap-uma"
                    value={newUmaId}
                    onChange={(e) => setNewUmaId(e.target.value)}
                    placeholder="123456789"
                    className="font-mono"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-email">Email (optional)</FieldLabel>
                  <Input
                    id="ap-email"
                    type="email"
                    value={newEmail}
                    onChange={(e) => setNewEmail(e.target.value)}
                    placeholder="racer@example.com"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-dc-user">Discord Username</FieldLabel>
                  <Input
                    id="ap-dc-user"
                    value={newDiscordUser}
                    onChange={(e) => setNewDiscordUser(e.target.value)}
                    placeholder="spechan"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-dc-id">Discord User ID</FieldLabel>
                  <Input
                    id="ap-dc-id"
                    value={newDiscordId}
                    onChange={(e) => setNewDiscordId(e.target.value)}
                    placeholder="112233445566778899"
                    className="font-mono"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-team">Team Name</FieldLabel>
                  <Input
                    id="ap-team"
                    value={newTeam}
                    onChange={(e) => setNewTeam(e.target.value)}
                    placeholder={
                      tournament.competition_mode === "team"
                        ? "Required for Team mode"
                        : "Optional"
                    }
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-seed">Seed #</FieldLabel>
                  <Input
                    id="ap-seed"
                    type="number"
                    min={1}
                    value={newSeed}
                    onChange={(e) => setNewSeed(e.target.value)}
                    placeholder="1"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ap-notes">Admin Notes</FieldLabel>
                  <Input
                    id="ap-notes"
                    value={newNotes}
                    onChange={(e) => setNewNotes(e.target.value)}
                    placeholder="Invited / Verified"
                  />
                </Field>
              </div>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <input
                    type="checkbox"
                    checked={newAutoConfirm}
                    onChange={(e) => setNewAutoConfirm(e.target.checked)}
                  />
                  Auto-confirm slot immediately (for free tournaments or admin
                  paid override)
                </label>
                <Button type="submit" size="sm" disabled={busyKey !== null}>
                  Save Player Record
                </Button>
              </div>
            </form>
          ) : null}

          {/* Bulk CSV Import Panel */}
          {showImportPanel && canOperate ? (
            <div className="flex flex-col gap-4 rounded-xl border border-cyan-500/30 bg-cyan-500/5 p-4">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-sm font-semibold text-cyan-300">
                  <FileSpreadsheetIcon className="size-4" aria-hidden="true" />
                  Bulk Import Players (CSV)
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    size="xs"
                    variant="outline"
                    render={
                      <a
                        href={getImportPlayersTemplateUrl(orgId, tournament.id)}
                        target="_blank"
                        rel="noopener noreferrer"
                      />
                    }
                  >
                    <DownloadIcon data-icon="inline-start" aria-hidden="true" />
                    Download Template CSV
                  </Button>
                  <Button
                    size="xs"
                    variant="ghost"
                    onClick={() => setShowImportPanel(false)}
                  >
                    Close
                  </Button>
                </div>
              </div>

              <p className="text-xs text-muted-foreground">
                Upload a <code>.csv</code> file (comma or semicolon separated)
                or paste rows directly. Supported columns:{" "}
                <code>
                  display_name, id_uma, email, username, discord_id,
                  discord_username, team_name, seed_number, admin_notes
                </code>
                .
              </p>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <Field>
                  <FieldLabel htmlFor="csv-file">Upload CSV File</FieldLabel>
                  <Input
                    id="csv-file"
                    type="file"
                    accept=".csv,text/csv"
                    onChange={handleCSVFileUpload}
                  />
                </Field>
                <Field>
                  <FieldLabel>Duplicate Handling</FieldLabel>
                  <Select
                    value={importMode}
                    onValueChange={(v) => {
                      if (v) setImportMode(v as "upsert" | "insert_only");
                    }}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue>
                        {importMode === "upsert"
                          ? "Upsert (Update existing players)"
                          : "Insert Only (Skip duplicates)"}
                      </SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem value="upsert">
                          Upsert (Update existing players)
                        </SelectItem>
                        <SelectItem value="insert_only">
                          Insert Only (Skip duplicates)
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </Field>
                <div className="flex items-end pb-2">
                  <label className="flex items-center gap-2 text-xs text-muted-foreground">
                    <input
                      type="checkbox"
                      checked={importAutoConfirm}
                      onChange={(e) => setImportAutoConfirm(e.target.checked)}
                    />
                    Auto-confirm imported players
                  </label>
                </div>
              </div>

              <textarea
                rows={5}
                value={csvText}
                onChange={(e) => setCsvText(e.target.value)}
                placeholder="display_name,id_uma,email,discord_id,discord_username,team_name,seed_number,admin_notes&#10;Special Week,123456789,spe@example.com,11223344,spechan,Team Spica,1,Verified"
                className="w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-xs focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              />

              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  disabled={busyKey !== null || !csvText.trim()}
                  onClick={() =>
                    void runAction("import-csv", async () => {
                      const rep = await bulkImportPlayersCSV(
                        orgId,
                        tournament.id,
                        {
                          csv_content: csvText,
                          mode: importMode,
                          auto_confirm: importAutoConfirm,
                        },
                      );
                      setImportReport(rep);
                      return `CSV import finished: ${rep.created} created, ${rep.updated} updated, ${rep.skipped} skipped, ${rep.errors.length} error(s).`;
                    })
                  }
                >
                  <UploadIcon data-icon="inline-start" aria-hidden="true" />
                  Run Bulk Import
                </Button>
              </div>

              {importReport ? (
                <Alert>
                  <CheckCircle2Icon aria-hidden="true" />
                  <AlertTitle>
                    Import Summary ({importReport.total_rows} rows processed)
                  </AlertTitle>
                  <AlertDescription className="flex flex-col gap-1 text-xs">
                    <span>
                      Created: <strong>{importReport.created}</strong> ·
                      Updated: <strong>{importReport.updated}</strong> ·
                      Skipped: <strong>{importReport.skipped}</strong> · Errors:{" "}
                      <strong>{importReport.errors.length}</strong>
                    </span>
                    {importReport.errors.slice(0, 5).map((e) => (
                      <span key={`${e.row}-${e.message}`} className="text-rose-400">
                        Row {e.row}: {e.message}
                      </span>
                    ))}
                  </AlertDescription>
                </Alert>
              ) : null}
            </div>
          ) : null}

          {/* Inline Edit Player Record Card */}
          {editingReg && canOperate ? (
            <form
              onSubmit={(e: FormEvent<HTMLFormElement>) => {
                e.preventDefault();
                void runAction(`edit-reg-${editingReg.id}`, async () => {
                  await adminUpdateRegistration(
                    orgId,
                    tournament.id,
                    editingReg.id,
                    {
                      entry_display_name: edName,
                      uma_id: edUmaId,
                      discord_id: edDiscordId,
                      discord_username: edDiscordUser,
                      team_name: edTeam,
                      admin_notes: edNotes,
                      seed_number: edSeed ? Number(edSeed) : 0,
                      reason: "Updated via OWI Player Directory",
                    },
                  );
                  setEditingReg(null);
                  return `Updated player record for ${edName}.`;
                });
              }}
              className="flex flex-col gap-3 rounded-xl border border-amber-500/40 bg-amber-500/5 p-4"
            >
              <div className="flex items-center justify-between">
                <span className="text-sm font-semibold text-amber-300">
                  Edit Player Record — {editingReg.entry_display_name} (@
                  {editingReg.username})
                </span>
                <Button
                  type="button"
                  size="xs"
                  variant="ghost"
                  onClick={() => setEditingReg(null)}
                >
                  Cancel
                </Button>
              </div>
              <FieldGroup className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <Field>
                  <FieldLabel htmlFor="ed-name">Display Name</FieldLabel>
                  <Input
                    id="ed-name"
                    required
                    value={edName}
                    onChange={(e) => setEdName(e.target.value)}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ed-uma">ID Uma</FieldLabel>
                  <Input
                    id="ed-uma"
                    value={edUmaId}
                    onChange={(e) => setEdUmaId(e.target.value)}
                    className="font-mono"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ed-dc-u">Discord Username</FieldLabel>
                  <Input
                    id="ed-dc-u"
                    value={edDiscordUser}
                    onChange={(e) => setEdDiscordUser(e.target.value)}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ed-dc-id">Discord User ID</FieldLabel>
                  <Input
                    id="ed-dc-id"
                    value={edDiscordId}
                    onChange={(e) => setEdDiscordId(e.target.value)}
                    className="font-mono"
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ed-team">Team Name</FieldLabel>
                  <Input
                    id="ed-team"
                    value={edTeam}
                    onChange={(e) => setEdTeam(e.target.value)}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="ed-seed">Seed #</FieldLabel>
                  <Input
                    id="ed-seed"
                    type="number"
                    min={0}
                    value={edSeed}
                    onChange={(e) => setEdSeed(e.target.value)}
                  />
                </Field>
                <Field className="sm:col-span-2">
                  <FieldLabel htmlFor="ed-notes">Admin Notes</FieldLabel>
                  <Input
                    id="ed-notes"
                    value={edNotes}
                    onChange={(e) => setEdNotes(e.target.value)}
                  />
                </Field>
              </FieldGroup>
              <div>
                <Button type="submit" size="sm" disabled={busyKey !== null}>
                  Save Player Changes
                </Button>
              </div>
            </form>
          ) : null}

          {/* Search & Filter Toolbar */}
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative flex-1 min-w-52">
              <SearchIcon className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
              <Input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search player name, ID Uma, Discord, team, email..."
                className="pl-8"
              />
            </div>
            <Select
              value={statusFilter}
              onValueChange={(v) => {
                if (v) setStatusFilter(v);
              }}
            >
              <SelectTrigger className="w-44">
                <SelectValue>
                  {STATUS_FILTER_LABELS[statusFilter] ?? statusFilter}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {Object.entries(STATUS_FILTER_LABELS).map(([k, label]) => (
                    <SelectItem key={k} value={k}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <Badge variant="outline">
              Showing {filtered.length} / {registrations.length}
            </Badge>
          </div>

          {filtered.length === 0 ? (
            <Empty>
              <EmptyHeader>
                <EmptyTitle>No matching player records</EmptyTitle>
                <EmptyDescription>
                  Open registration, add players manually, or import from CSV.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Player</TableHead>
                    <TableHead>ID Uma</TableHead>
                    <TableHead>Discord</TableHead>
                    <TableHead>Registration</TableHead>
                    <TableHead>Payment</TableHead>
                    <TableHead>Participant &amp; Seed</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filtered.map((reg) => (
                    <TableRow key={reg.id}>
                      <TableCell>
                        <div className="flex flex-col">
                          <span className="font-medium">
                            {reg.entry_display_name}
                          </span>
                          <span className="text-xs text-muted-foreground">
                            @{reg.username}
                            {reg.team_name ? ` · Team ${reg.team_name}` : ""}
                          </span>
                          {reg.admin_notes ? (
                            <span className="text-[11px] text-amber-300/90">
                              Note: {reg.admin_notes}
                            </span>
                          ) : null}
                        </div>
                      </TableCell>
                      <TableCell className="font-mono text-xs font-medium">
                        {reg.uma_id || "—"}
                      </TableCell>
                      <TableCell className="text-xs">
                        {reg.discord_username || reg.discord_id ? (
                          <div className="flex flex-col">
                            <span>{reg.discord_username || "Linked"}</span>
                            {reg.discord_id ? (
                              <span className="font-mono text-[10px] text-muted-foreground">
                                {reg.discord_id}
                              </span>
                            ) : null}
                          </div>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </TableCell>
                      <TableCell>
                        <Badge variant="outline">{reg.status}</Badge>
                      </TableCell>
                      <TableCell>
                        {reg.payment ? (
                          <Badge variant="secondary">
                            {reg.payment.status}
                          </Badge>
                        ) : (
                          <span className="text-xs text-muted-foreground">
                            Free
                          </span>
                        )}
                      </TableCell>
                      <TableCell>
                        {reg.participant ? (
                          <div className="flex items-center gap-1.5">
                            <Badge>{reg.participant.status}</Badge>
                            {reg.participant.seed_number ? (
                              <Badge variant="outline" className="font-mono">
                                #{reg.participant.seed_number}
                              </Badge>
                            ) : null}
                          </div>
                        ) : (
                          <span className="text-xs text-muted-foreground">
                            Not confirmed
                          </span>
                        )}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex flex-wrap justify-end gap-1">
                          {canOperate ? (
                            <Button
                              size="xs"
                              variant="ghost"
                              disabled={busyKey !== null}
                              onClick={() => openEdit(reg)}
                              aria-label={`Edit ${reg.entry_display_name}`}
                            >
                              <Edit3Icon className="size-3.5" aria-hidden="true" />
                            </Button>
                          ) : null}
                          {canOperate &&
                          reg.status !== "confirmed" &&
                          reg.status !== "rejected" &&
                          reg.status !== "withdrawn" ? (
                            <>
                              <Button
                                size="xs"
                                disabled={busyKey !== null}
                                onClick={() =>
                                  void runAction(
                                    `confirm-${reg.id}`,
                                    async () => {
                                      await confirmTournamentRegistration(
                                        orgId,
                                        tournament.id,
                                        reg.id,
                                        "confirmed by organizer",
                                      );
                                      return `Confirmed ${reg.entry_display_name}.`;
                                    },
                                  )
                                }
                              >
                                Confirm
                              </Button>
                              <Button
                                size="xs"
                                variant="destructive"
                                disabled={busyKey !== null}
                                onClick={() =>
                                  setConfirmModal({
                                    key: `reject-${reg.id}`,
                                    title: `Reject Registration for ${reg.entry_display_name}?`,
                                    description:
                                      "Player will be notified immediately and removed from active roster.",
                                    confirmLabel: "Reject",
                                    variant: "destructive",
                                    requireReason: true,
                                    reasonPlaceholder: "Incomplete data / duplicate...",
                                    action: async (reason) => {
                                      await rejectTournamentRegistration(
                                        orgId,
                                        tournament.id,
                                        reg.id,
                                        reason,
                                      );
                                      return `Rejected ${reg.entry_display_name}.`;
                                    },
                                  })
                                }
                              >
                                Reject
                              </Button>
                            </>
                          ) : null}
                          {canOperate &&
                          tournament.status === "check_in" &&
                          reg.participant &&
                          reg.participant.status === "confirmed" ? (
                            <Button
                              size="xs"
                              variant="outline"
                              disabled={busyKey !== null}
                              onClick={() =>
                                void runAction(`ci-${reg.id}`, async () => {
                                  await checkInParticipant(
                                    orgId,
                                    tournament.id,
                                    reg.participant!.id,
                                  );
                                  return `Checked in ${reg.entry_display_name}.`;
                                })
                              }
                            >
                              Check In
                            </Button>
                          ) : null}
                          {canOperate &&
                          reg.participant &&
                          reg.participant.status !== "disqualified" ? (
                            <Button
                              size="xs"
                              variant="ghost"
                              className="text-amber-400 hover:text-amber-300"
                              disabled={busyKey !== null}
                              onClick={() =>
                                setConfirmModal({
                                  key: `dq-${reg.participant!.id}`,
                                  title: `Disqualify ${reg.entry_display_name}?`,
                                  description:
                                    "Marks participant as disqualified and sends an official notification.",
                                  confirmLabel: "Disqualify",
                                  variant: "destructive",
                                  requireReason: true,
                                  reasonPlaceholder: "No-show / rule violation...",
                                  action: async (reason) => {
                                    await updateParticipant(
                                      orgId,
                                      tournament.id,
                                      reg.participant!.id,
                                      { status: "disqualified", reason },
                                    );
                                    return `Disqualified ${reg.entry_display_name}.`;
                                  },
                                })
                              }
                            >
                              <XCircleIcon className="size-3.5" aria-hidden="true" />
                              DQ
                            </Button>
                          ) : null}
                          {canOperate ? (
                            <Button
                              size="xs"
                              variant="ghost"
                              className="text-rose-400 hover:text-rose-300"
                              disabled={busyKey !== null}
                              onClick={() =>
                                setConfirmModal({
                                  key: `del-reg-${reg.id}`,
                                  title: `Delete Record for ${reg.entry_display_name}?`,
                                  description:
                                    "Permanently removes this registration record. Protected records with settled payments or race results are automatically blocked by the backend.",
                                  confirmLabel: "Delete Record",
                                  variant: "destructive",
                                  requireReason: true,
                                  reasonPlaceholder: "Test entry / accidental duplicate...",
                                  action: async (reason) => {
                                    await adminDeleteRegistration(
                                      orgId,
                                      tournament.id,
                                      reg.id,
                                      reason,
                                    );
                                    return `Deleted record for ${reg.entry_display_name}.`;
                                  },
                                })
                              }
                              aria-label={`Delete ${reg.entry_display_name}`}
                            >
                              <Trash2Icon className="size-3.5" aria-hidden="true" />
                            </Button>
                          ) : null}
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>

      <ConfirmActionDialog
        open={confirmModal !== null}
        title={confirmModal?.title ?? ""}
        description={confirmModal?.description ?? ""}
        confirmLabel={confirmModal?.confirmLabel ?? "Confirm"}
        variant={confirmModal?.variant ?? "default"}
        requireReason={confirmModal?.requireReason}
        reasonPlaceholder={confirmModal?.reasonPlaceholder}
        busy={busyKey !== null}
        onClose={() => setConfirmModal(null)}
        onConfirm={async (reason) => {
          if (!confirmModal) return;
          const m = confirmModal;
          setConfirmModal(null);
          await runAction(m.key, () => m.action(reason));
        }}
      />
    </div>
  );
}
