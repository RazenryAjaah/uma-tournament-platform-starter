package tournament

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestBuildPlayersWorkbookGeneratesMultiSheetFormattedXLSX(t *testing.T) {
	now := time.Now().UTC()
	seed := 1
	tourn := Tournament{
		Title:            "OWI Team Cup 2026",
		Slug:             "owi-team-cup",
		Status:           StatusRegistrationOpen,
		CompetitionMode:  "team",
		DraftScope:       "per_match",
		FormatType:       "single_elimination",
		RegistrationType: "paid",
		EntryFeeAmount:   50000,
		EntryFeeCurrency: "IDR",
		MaxParticipants:  18,
		MaxTeams:         6,
		TeamSize:         3,
	}
	rows := []PlayerExportRow{
		{
			PlayerID:           "usr-1",
			UmaID:              "123456789012",
			DiscordID:          "1571021842586665020",
			DiscordUsername:    "rudolf_cap",
			DisplayName:        "Symboli Rudolf",
			Username:           "rudolf",
			Email:              "rudolf@example.com",
			TeamName:           "Spica",
			RegistrationStatus: "confirmed",
			PaymentStatus:      "approved",
			ParticipantStatus:  "checked_in",
			SeedNumber:         &seed,
			CheckedInAt:        &now,
			DraftedUmas:        "Oguri Cap | Gold Ship",
			AdminNotes:         "=SUM(A1:A2)", // formula injection test
		},
	}
	teams := []TeamDetail{
		{
			ID:          "tm-1",
			Name:        "Spica",
			Tag:         "SPC",
			Status:      "complete",
			CaptainName: "Symboli Rudolf",
			InviteCode:  "OWI-AB12",
			Members: []TeamMemberInfo{
				{DisplayName: "Symboli Rudolf", UmaID: "123456789012", MemberRole: "captain"},
			},
		},
	}

	raw, err := BuildPlayersWorkbook(tourn, rows, teams)
	if err != nil {
		t.Fatalf("BuildPlayersWorkbook failed: %v", err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("open generated xlsx: %v", err)
	}
	defer func() { _ = wb.Close() }()

	sheets := wb.GetSheetList()
	if len(sheets) != 3 {
		t.Fatalf("expected 3 sheets (Ringkasan, Daftar Peserta, Daftar Tim), got %v", sheets)
	}
	// Verify long Discord ID preserved as exact text string and formula neutralized.
	dcID, err := wb.GetCellValue("Daftar Peserta", "F3")
	if err != nil || dcID != "1571021842586665020" {
		t.Fatalf("expected exact Discord ID string, got %q (err=%v)", dcID, err)
	}
	notes, err := wb.GetCellValue("Daftar Peserta", "O3")
	if err != nil || notes != "'=SUM(A1:A2)" {
		t.Fatalf("expected formula-neutralized notes, got %q (err=%v)", notes, err)
	}
}
