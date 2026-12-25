package tournament

import (
	"fmt"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

var wibLocation = time.FixedZone("WIB", 7*3600)

func formatWIB(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.In(wibLocation).Format("02 Jan 2006 15:04 WIB")
}

func formatStatusLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "confirmed":
		return "Confirmed"
	case "checked_in":
		return "Checked-In"
	case "active":
		return "Active"
	case "approved":
		return "Approved"
	case "free":
		return "Gratis"
	case "awaiting_payment":
		return "Menunggu Bayar"
	case "payment_submitted", "proof_submitted", "under_review":
		return "Verifikasi Bayar"
	case "pending", "unpaid", "registered":
		return "Pending"
	case "rejected":
		return "Ditolak"
	case "disqualified":
		return "DQ"
	case "cancelled", "withdrawn":
		return "Batal / Mundur"
	case "refunded":
		return "Refund"
	case "":
		return "-"
	default:
		return raw
	}
}

// BuildPlayersWorkbook generates a styled, multi-sheet Excel (.xlsx) report for a tournament:
//   - Sheet 1: Ringkasan Turnamen
//   - Sheet 2: Daftar Peserta (with Text-formatted Uma ID / Discord ID, AutoFilter, Freeze Panes, colored status cells)
//   - Sheet 3: Daftar Tim (when team tournament or teams exist)
func BuildPlayersWorkbook(t Tournament, rows []PlayerExportRow, teams []TeamDetail) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const summarySheet = "Ringkasan"
	const playersSheet = "Daftar Peserta"
	const teamsSheet = "Daftar Tim"

	_ = f.SetSheetName("Sheet1", summarySheet)
	_, _ = f.NewSheet(playersSheet)

	// Shared styles
	bannerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "#FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#0F172A"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	subBannerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Italic: true, Size: 10, Color: "#A7F3D0", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#1E293B"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#065F46"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    thinBorders("#CBD5E1"),
	})
	labelStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#1E293B", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F1F5F9"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorders("#CBD5E1"),
	})
	valStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", WrapText: true},
		Border:    thinBorders("#CBD5E1"),
	})

	rowEvenStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    thinBorders("#E2E8F0"),
	})
	rowOddStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    thinBorders("#E2E8F0"),
	})
	textEvenStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Color: "#0F172A", Family: "Consolas"},
		Alignment:    &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:       thinBorders("#E2E8F0"),
		CustomNumFmt: strPtr("@"),
	})
	textOddStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Color: "#0F172A", Family: "Consolas"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"#F8FAFC"}, Pattern: 1},
		Alignment:    &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:       thinBorders("#E2E8F0"),
		CustomNumFmt: strPtr("@"),
	})
	centerEvenStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#E2E8F0"),
	})
	centerOddStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#E2E8F0"),
	})

	statusGreenStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#065F46", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#D1FAE5"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#CBD5E1"),
	})
	statusAmberStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#92400E", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#FEF3C7"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#CBD5E1"),
	})
	statusRedStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#991B1B", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#FEE2E2"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#CBD5E1"),
	})
	statusNeutralStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#334155", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#F1F5F9"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#CBD5E1"),
	})

	pickStatusStyle := func(st string) int {
		switch strings.ToLower(strings.TrimSpace(st)) {
		case "confirmed", "checked_in", "active", "approved", "free":
			return statusGreenStyle
		case "awaiting_payment", "payment_submitted", "proof_submitted", "under_review", "pending", "unpaid", "registered":
			return statusAmberStyle
		case "rejected", "disqualified", "cancelled", "withdrawn", "refunded":
			return statusRedStyle
		default:
			return statusNeutralStyle
		}
	}

	// ==================== SHEET 1: RINGKASAN ====================
	_ = f.MergeCell(summarySheet, "A1", "D1")
	_ = f.SetCellValue(summarySheet, "A1", fmt.Sprintf("OWI — LAPORAN PESERTA TURNAMEN: %s", sanitizeCSVCell(t.Title)))
	_ = f.SetCellStyle(summarySheet, "A1", "D1", bannerStyle)
	_ = f.SetRowHeight(summarySheet, 1, 30)

	_ = f.MergeCell(summarySheet, "A2", "D2")
	_ = f.SetCellValue(summarySheet, "A2", fmt.Sprintf("Diekspor pada %s | Slug: %s", time.Now().In(wibLocation).Format("02 Jan 2006 15:04 WIB"), t.Slug))
	_ = f.SetCellStyle(summarySheet, "A2", "D2", subBannerStyle)
	_ = f.SetRowHeight(summarySheet, 2, 20)

	confirmedCnt := 0
	checkedInCnt := 0
	pendingCnt := 0
	for _, r := range rows {
		if r.RegistrationStatus == "confirmed" {
			confirmedCnt++
		} else if r.RegistrationStatus == "awaiting_payment" || r.RegistrationStatus == "payment_submitted" || r.RegistrationStatus == "pending" {
			pendingCnt++
		}
		if r.CheckedInAt != nil {
			checkedInCnt++
		}
	}

	modeLabel := "Individual (Max 64 Pemain · Tanpa Draft)"
	capLabel := fmt.Sprintf("%d Pemain", t.MaxParticipants)
	if t.CompetitionMode == "team" {
		modeLabel = fmt.Sprintf("Team (%d Pemain/Tim · Draft %s)", t.TeamSize, strings.ReplaceAll(t.DraftScope, "_", " "))
		capLabel = fmt.Sprintf("%d Tim / %d Pemain", t.MaxTeams, t.MaxParticipants)
	}
	feeLabel := "Gratis"
	if t.RegistrationType == "paid" {
		feeLabel = fmt.Sprintf("%s %d", t.EntryFeeCurrency, t.EntryFeeAmount)
	}
	trackSummary := "Ditentukan lewat Draft Tim (Track -> Kondisi -> Uma)"
	if t.CompetitionMode == "individual" {
		if t.RaceConditions != nil && t.RaceConditions.Default != nil && t.RaceConditions.Default.TrackName != "" {
			rc := t.RaceConditions.Default
			trackSummary = fmt.Sprintf("%s %dm (%s · %s) | %s · %s · %s",
				rc.TrackName, rc.DistanceMeters, strings.ToUpper(rc.Surface), strings.Title(rc.Direction),
				strings.Title(rc.GroundCondition), strings.Title(rc.Weather), strings.Title(rc.Season))
		} else {
			trackSummary = "Belum diatur oleh panitia"
		}
	}

	summaryRows := [][2]string{
		{"Nama Turnamen", sanitizeCSVCell(t.Title)},
		{"Status Turnamen", string(t.Status)},
		{"Mode Kompetisi", modeLabel},
		{"Format Bracket", strings.ReplaceAll(t.FormatType, "_", " ")},
		{"Kapasitas Maksimal", capLabel},
		{"Biaya Pendaftaran", feeLabel},
		{"Track & Kondisi Utama", trackSummary},
		{"Total Pendaftar", fmt.Sprintf("%d", len(rows))},
		{"Peserta Terkonfirmasi", fmt.Sprintf("%d", confirmedCnt)},
		{"Peserta Check-In", fmt.Sprintf("%d", checkedInCnt)},
		{"Menunggu Konfirmasi/Bayar", fmt.Sprintf("%d", pendingCnt)},
		{"Total Tim Terbentuk", fmt.Sprintf("%d", len(teams))},
	}

	for i, item := range summaryRows {
		rIdx := i + 4
		_ = f.SetCellValue(summarySheet, fmt.Sprintf("A%d", rIdx), item[0])
		_ = f.MergeCell(summarySheet, fmt.Sprintf("B%d", rIdx), fmt.Sprintf("D%d", rIdx))
		_ = f.SetCellValue(summarySheet, fmt.Sprintf("B%d", rIdx), item[1])
		_ = f.SetCellStyle(summarySheet, fmt.Sprintf("A%d", rIdx), fmt.Sprintf("A%d", rIdx), labelStyle)
		_ = f.SetCellStyle(summarySheet, fmt.Sprintf("B%d", rIdx), fmt.Sprintf("D%d", rIdx), valStyle)
		_ = f.SetRowHeight(summarySheet, rIdx, 22)
	}

	_ = f.SetColWidth(summarySheet, "A", "A", 28)
	_ = f.SetColWidth(summarySheet, "B", "D", 26)

	// ==================== SHEET 2: DAFTAR PESERTA ====================
	headers := []string{
		"No",
		"Nama Trainer",
		"Username",
		"ID Uma",
		"Discord",
		"Discord ID",
		"Tim",
		"Seed",
		"Status Registrasi",
		"Status Pembayaran",
		"Status Peserta",
		"Check-In (WIB)",
		"Drafted Uma",
		"Email",
		"Catatan Panitia",
		"ID Player",
	}

	_ = f.MergeCell(playersSheet, "A1", "P1")
	_ = f.SetCellValue(playersSheet, "A1", fmt.Sprintf("DAFTAR PESERTA — %s", sanitizeCSVCell(t.Title)))
	_ = f.SetCellStyle(playersSheet, "A1", "P1", bannerStyle)
	_ = f.SetRowHeight(playersSheet, 1, 28)

	for colIdx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 2)
		_ = f.SetCellValue(playersSheet, cell, h)
	}
	_ = f.SetCellStyle(playersSheet, "A2", "P2", headerStyle)
	_ = f.SetRowHeight(playersSheet, 2, 24)

	for i, row := range rows {
		rIdx := i + 3
		isOdd := i%2 == 1
		baseStyle := rowEvenStyle
		textStyle := textEvenStyle
		centerStyle := centerEvenStyle
		if isOdd {
			baseStyle = rowOddStyle
			textStyle = textOddStyle
			centerStyle = centerOddStyle
		}

		seedVal := "-"
		if row.SeedNumber != nil {
			seedVal = fmt.Sprintf("#%d", *row.SeedNumber)
		}
		discordTag := row.DiscordUsername
		if discordTag != "" && !strings.HasPrefix(discordTag, "@") {
			discordTag = "@" + discordTag
		}

		vals := []any{
			i + 1,
			sanitizeCSVCell(row.DisplayName),
			sanitizeCSVCell(row.Username),
			sanitizeCSVCell(row.UmaID),
			sanitizeCSVCell(discordTag),
			sanitizeCSVCell(row.DiscordID),
			sanitizeCSVCell(row.TeamName),
			seedVal,
			formatStatusLabel(row.RegistrationStatus),
			formatStatusLabel(row.PaymentStatus),
			formatStatusLabel(row.ParticipantStatus),
			formatWIB(row.CheckedInAt),
			sanitizeCSVCell(row.DraftedUmas),
			sanitizeCSVCell(row.Email),
			sanitizeCSVCell(row.AdminNotes),
			sanitizeCSVCell(row.PlayerID),
		}

		for cIdx, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx)
			if cIdx == 3 || cIdx == 5 || cIdx == 15 {
				_ = f.SetCellStr(playersSheet, cell, fmt.Sprint(v))
				_ = f.SetCellStyle(playersSheet, cell, cell, textStyle)
			} else if cIdx == 0 || cIdx == 7 || cIdx == 11 {
				_ = f.SetCellValue(playersSheet, cell, v)
				_ = f.SetCellStyle(playersSheet, cell, cell, centerStyle)
			} else if cIdx == 8 {
				_ = f.SetCellValue(playersSheet, cell, v)
				_ = f.SetCellStyle(playersSheet, cell, cell, pickStatusStyle(row.RegistrationStatus))
			} else if cIdx == 9 {
				_ = f.SetCellValue(playersSheet, cell, v)
				_ = f.SetCellStyle(playersSheet, cell, cell, pickStatusStyle(row.PaymentStatus))
			} else if cIdx == 10 {
				_ = f.SetCellValue(playersSheet, cell, v)
				_ = f.SetCellStyle(playersSheet, cell, cell, pickStatusStyle(row.ParticipantStatus))
			} else {
				_ = f.SetCellValue(playersSheet, cell, v)
				_ = f.SetCellStyle(playersSheet, cell, cell, baseStyle)
			}
		}
		_ = f.SetRowHeight(playersSheet, rIdx, 21)
	}

	lastRow := max(2, len(rows)+2)
	_ = f.AutoFilter(playersSheet, fmt.Sprintf("A2:P%d", lastRow), nil)
	_ = f.SetPanes(playersSheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      2,
		TopLeftCell: "A3",
		ActivePane:  "bottomLeft",
	})

	colWidths := map[string]float64{
		"A": 6, "B": 24, "C": 18, "D": 16, "E": 20, "F": 22, "G": 22,
		"H": 9, "I": 18, "J": 18, "K": 16, "L": 22, "M": 30, "N": 26, "O": 28, "P": 38,
	}
	for col, w := range colWidths {
		_ = f.SetColWidth(playersSheet, col, col, w)
	}

	// ==================== SHEET 3: DAFTAR TIM ====================
	if t.CompetitionMode == "team" || len(teams) > 0 {
		_, _ = f.NewSheet(teamsSheet)
		_ = f.MergeCell(teamsSheet, "A1", "I1")
		_ = f.SetCellValue(teamsSheet, "A1", fmt.Sprintf("DAFTAR TIM & ROSTER — %s", sanitizeCSVCell(t.Title)))
		_ = f.SetCellStyle(teamsSheet, "A1", "I1", bannerStyle)
		_ = f.SetRowHeight(teamsSheet, 1, 28)

		teamHeaders := []string{"No", "Nama Tim", "Tag", "Status Tim", "Kapten", "Anggota 1", "Anggota 2", "Anggota 3", "Kode Invite"}
		for idx, h := range teamHeaders {
			cell, _ := excelize.CoordinatesToCellName(idx+1, 2)
			_ = f.SetCellValue(teamsSheet, cell, h)
		}
		_ = f.SetCellStyle(teamsSheet, "A2", "I2", headerStyle)
		_ = f.SetRowHeight(teamsSheet, 2, 24)

		for i, tm := range teams {
			rIdx := i + 3
			baseStyle := rowEvenStyle
			centerStyle := centerEvenStyle
			textStyle := textEvenStyle
			if i%2 == 1 {
				baseStyle = rowOddStyle
				centerStyle = centerOddStyle
				textStyle = textOddStyle
			}
			memberLabels := [3]string{"-", "-", "-"}
			for mIdx, m := range tm.Members {
				if mIdx >= 3 {
					break
				}
				label := m.DisplayName
				if m.UmaID != "" {
					label += fmt.Sprintf(" (%s)", m.UmaID)
				}
				if m.MemberRole == "captain" {
					label += " [Captain]"
				}
				memberLabels[mIdx] = sanitizeCSVCell(label)
			}

			vals := []any{
				i + 1,
				sanitizeCSVCell(tm.Name),
				sanitizeCSVCell(tm.Tag),
				strings.ToUpper(tm.Status),
				sanitizeCSVCell(tm.CaptainName),
				memberLabels[0],
				memberLabels[1],
				memberLabels[2],
				sanitizeCSVCell(tm.InviteCode),
			}
			for cIdx, v := range vals {
				cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx)
				_ = f.SetCellValue(teamsSheet, cell, v)
				switch cIdx {
				case 0, 2:
					_ = f.SetCellStyle(teamsSheet, cell, cell, centerStyle)
				case 3:
					_ = f.SetCellStyle(teamsSheet, cell, cell, pickStatusStyle(tm.Status))
				case 8:
					_ = f.SetCellStyle(teamsSheet, cell, cell, textStyle)
				default:
					_ = f.SetCellStyle(teamsSheet, cell, cell, baseStyle)
				}
			}
			_ = f.SetRowHeight(teamsSheet, rIdx, 22)
		}

		teamWidths := map[string]float64{"A": 6, "B": 24, "C": 10, "D": 14, "E": 22, "F": 28, "G": 28, "H": 28, "I": 16}
		for col, w := range teamWidths {
			_ = f.SetColWidth(teamsSheet, col, col, w)
		}
		_ = f.SetPanes(teamsSheet, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"})
	}

	idx, _ := f.GetSheetIndex(playersSheet)
	f.SetActiveSheet(idx)

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("encode players xlsx: %w", err)
	}
	return buf.Bytes(), nil
}

// BuildPaymentsWorkbook generates a styled Excel (.xlsx) finance report with currency formatting & totals.
func BuildPaymentsWorkbook(t Tournament, payments []Payment) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheet = "Laporan Finance"
	_ = f.SetSheetName("Sheet1", sheet)

	bannerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 13, Color: "#FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#0F172A"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 1},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#FFFFFF", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#065F46"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorders("#CBD5E1"),
	})
	baseStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    thinBorders("#E2E8F0"),
	})
	currencyStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Color: "#0F172A", Family: "Calibri"},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:       thinBorders("#E2E8F0"),
		CustomNumFmt: strPtr("#,##0"),
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Bold: true, Size: 10, Color: "#065F46", Family: "Calibri"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"#D1FAE5"}, Pattern: 1},
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:       thinBorders("#94A3B8"),
		CustomNumFmt: strPtr("#,##0"),
	})
	totalLabelStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "#0F172A", Family: "Calibri"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#E2E8F0"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    thinBorders("#94A3B8"),
	})

	_ = f.MergeCell(sheet, "A1", "M1")
	_ = f.SetCellValue(sheet, "A1", fmt.Sprintf("LAPORAN PEMBAYARAN — %s (%s)", sanitizeCSVCell(t.Title), time.Now().In(wibLocation).Format("02 Jan 2006 15:04 WIB")))
	_ = f.SetCellStyle(sheet, "A1", "M1", bannerStyle)
	_ = f.SetRowHeight(sheet, 1, 28)

	headers := []string{
		"No", "Nama Peserta/Kapten", "Username", "Metode", "Order ID", "Tipe Bayar",
		"Nominal", "Refund", "Mata Uang", "Status", "Bukti / Referensi", "Diverifikasi (WIB)", "Catatan Verifikasi",
	}
	for idx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 2)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.SetCellStyle(sheet, "A2", "M2", headerStyle)
	_ = f.SetRowHeight(sheet, 2, 24)

	for i, p := range payments {
		rIdx := i + 3
		vals := []any{
			i + 1,
			sanitizeCSVCell(p.EntryDisplayName),
			sanitizeCSVCell(p.Username),
			sanitizeCSVCell(p.Provider),
			sanitizeCSVCell(p.ProviderOrderID),
			sanitizeCSVCell(p.ProviderPaymentType),
			p.Amount,
			p.RefundedAmount,
			sanitizeCSVCell(p.Currency),
			formatStatusLabel(string(p.Status)),
			sanitizeCSVCell(p.ProofReference),
			formatWIB(p.VerifiedAt),
			sanitizeCSVCell(p.VerificationReason),
		}
		for cIdx, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx)
			_ = f.SetCellValue(sheet, cell, v)
			if cIdx == 6 || cIdx == 7 {
				_ = f.SetCellStyle(sheet, cell, cell, currencyStyle)
			} else {
				_ = f.SetCellStyle(sheet, cell, cell, baseStyle)
			}
		}
		_ = f.SetRowHeight(sheet, rIdx, 21)
	}

	if len(payments) > 0 {
		totalRow := len(payments) + 3
		_ = f.MergeCell(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("F%d", totalRow))
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "TOTAL")
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", totalRow), fmt.Sprintf("F%d", totalRow), totalLabelStyle)
		_ = f.SetCellFormula(sheet, fmt.Sprintf("G%d", totalRow), fmt.Sprintf("SUM(G3:G%d)", totalRow-1))
		_ = f.SetCellFormula(sheet, fmt.Sprintf("H%d", totalRow), fmt.Sprintf("SUM(H3:H%d)", totalRow-1))
		_ = f.SetCellStyle(sheet, fmt.Sprintf("G%d", totalRow), fmt.Sprintf("H%d", totalRow), totalStyle)
		_ = f.SetRowHeight(sheet, totalRow, 24)
	}

	widths := map[string]float64{
		"A": 6, "B": 24, "C": 18, "D": 15, "E": 26, "F": 16,
		"G": 16, "H": 16, "I": 10, "J": 16, "K": 28, "L": 22, "M": 28,
	}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}
	_ = f.AutoFilter(sheet, fmt.Sprintf("A2:M%d", max(2, len(payments)+2)), nil)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 2, TopLeftCell: "A3", ActivePane: "bottomLeft"})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("encode payments xlsx: %w", err)
	}
	return buf.Bytes(), nil
}

func thinBorders(hexColor string) []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: hexColor, Style: 1},
		{Type: "top", Color: hexColor, Style: 1},
		{Type: "right", Color: hexColor, Style: 1},
		{Type: "bottom", Color: hexColor, Style: 1},
	}
}

func strPtr(s string) *string { return &s }
