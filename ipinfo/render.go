package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/fatih/color"
	"golang.org/x/term"
)

const (
	sideLayoutMinWidth = 110
	sideLayoutMaxWidth = 144
	forcedSideWidth    = 116
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*m`)

type renderOptions struct {
	Lang     string
	Layout   string
	DiffOnly bool
}

type styledLine struct {
	plain  string
	styled string
}

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

func runeDisplayWidth(r rune) int {
	if r == 0 {
		return 0
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if r < 128 {
		return 1
	}
	// East Asian Wide / Fullwidth ranges commonly used in CJK terminals.
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r == 0x2329 || r == 0x232A,
		r >= 0x2E80 && r <= 0x303E,
		r >= 0x3040 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE10 && r <= 0xFE19,
		r >= 0xFE30 && r <= 0xFE6F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x20000 && r <= 0x2FFFD,
		r >= 0x30000 && r <= 0x3FFFD:
		return 2
	default:
		return 1
	}
}

func displayWidth(s string) int {
	clean := stripANSI(s)
	w := 0
	for _, r := range clean {
		w += runeDisplayWidth(r)
	}
	return w
}

func truncatePlain(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if displayWidth(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	target := maxW - 1
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if w+rw > target {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

func padRightStyled(styled string, targetW int) string {
	cur := displayWidth(styled)
	if cur >= targetW {
		return styled
	}
	return styled + strings.Repeat(" ", targetW-cur)
}

func resolveLayout(pref string) (string, int) {
	fd := int(os.Stdout.Fd())
	isTTY := term.IsTerminal(fd)
	termW := 0
	if isTTY {
		if w, _, err := term.GetSize(fd); err == nil {
			termW = w
		}
	}

	switch strings.ToLower(strings.TrimSpace(pref)) {
	case layoutSide:
		w := termW
		if w < sideLayoutMinWidth {
			w = forcedSideWidth
		}
		if w > sideLayoutMaxWidth {
			w = sideLayoutMaxWidth
		}
		return layoutSide, w
	case layoutStack:
		w := termW
		if w <= 0 {
			w = 80
		}
		if w > 100 {
			w = 100
		}
		return layoutStack, w
	default:
		if isTTY && termW >= sideLayoutMinWidth {
			w := termW
			if w > sideLayoutMaxWidth {
				w = sideLayoutMaxWidth
			}
			return layoutSide, w
		}
		w := termW
		if w <= 0 {
			w = 80
		}
		if w > 100 {
			w = 100
		}
		return layoutStack, w
	}
}

func renderCompare(res *CompareResult, opts renderOptions) string {
	layout, width := resolveLayout(opts.Layout)
	return renderCompareWithLayout(res, opts, layout, width)
}

func renderCompareWithLayout(res *CompareResult, opts renderOptions, layout string, totalW int) string {
	cHdr := color.New(color.Bold, color.FgWhite)
	cDim := color.New(color.Faint)
	cErr := color.New(color.FgRed, color.Bold)
	cOk := color.New(color.FgGreen)
	cWarn := color.New(color.FgYellow, color.Bold)

	var out strings.Builder

	// Build header summary bar.
	parts := []string{cHdr.Sprintf("IP: %s", res.Summary.IP)}
	if res.Summary.Bogon {
		parts = append(parts, cWarn.Sprint("Bogon: true (skipped API lookup)"))
		out.WriteString(strings.Join(parts, "  |  "))
		out.WriteByte('\n')
		return out.String()
	}

	if lat, ok := res.Summary.LatencyMs[modeIPLark]; ok {
		tag := fmt.Sprintf("iplark: %dms", lat)
		if res.Summary.Cached[modeIPLark] {
			tag = "iplark: cached"
		}
		if res.Summary.Errors[modeIPLark] != "" {
			parts = append(parts, cErr.Sprint("iplark: error"))
		} else {
			parts = append(parts, tag)
		}
	}
	if lat, ok := res.Summary.LatencyMs[modeLite]; ok {
		tag := fmt.Sprintf("lite: %dms", lat)
		if res.Summary.Cached[modeLite] {
			tag = "lite: cached"
		}
		if res.Summary.Errors[modeLite] != "" {
			parts = append(parts, cErr.Sprint("lite: error"))
		} else {
			parts = append(parts, tag)
		}
	}
	if res.Summary.Compared > 0 {
		ratio := res.Summary.MatchRatio()
		if res.Summary.AllMatch != nil && *res.Summary.AllMatch {
			parts = append(parts, cOk.Sprintf("Match: %s", ratio))
		} else {
			parts = append(parts, cWarn.Sprintf("Match: %s", ratio))
		}
	}

	out.WriteString(strings.Join(parts, cDim.Sprint("  |  ")))
	out.WriteByte('\n')

	// Single-column render for --only lite (no iplark-only block to show).
	if res.Summary.Mode == modeLite {
		if totalW < 64 {
			totalW = 64
		}
		out.WriteString(cDim.Sprint(strings.Repeat("─", totalW)))
		out.WriteByte('\n')
		for _, ln := range buildSharedLines(res, totalW, opts.DiffOnly) {
			out.WriteString(ln.styled)
			out.WriteByte('\n')
		}
		return out.String()
	}

	if layout == layoutSide {
		if totalW < sideLayoutMinWidth {
			totalW = forcedSideWidth
		}
		sep := " │ "
		leftW := int(float64(totalW-3) * 0.54)
		rightW := totalW - 3 - leftW

		leftLines := buildSharedLines(res, leftW, opts.DiffOnly)
		rightLines := buildIPLarkOnlyLines(res, rightW, opts.Lang)

		out.WriteString(cDim.Sprint(strings.Repeat("─", leftW) + "─┬─" + strings.Repeat("─", rightW)))
		out.WriteByte('\n')

		leftTitle := "Shared (iplark vs lite)"
		if res.Summary.Mode == modeIPLark {
			leftTitle = "Shared Fields (iplark)"
		}
		rightTitle := "iplark Only"
		headerLeft := cHdr.Sprint(truncatePlain(leftTitle, leftW))
		headerRight := cHdr.Sprint(truncatePlain(rightTitle, rightW))
		out.WriteString(padRightStyled(headerLeft, leftW) + cDim.Sprint(sep) + headerRight + "\n")

		out.WriteString(cDim.Sprint(strings.Repeat("─", leftW) + "─┼─" + strings.Repeat("─", rightW)))
		out.WriteByte('\n')

		rows := len(leftLines)
		if len(rightLines) > rows {
			rows = len(rightLines)
		}
		for i := 0; i < rows; i++ {
			lStr := ""
			if i < len(leftLines) {
				lStr = leftLines[i].styled
			}
			rStr := ""
			if i < len(rightLines) {
				rStr = rightLines[i].styled
			}
			out.WriteString(padRightStyled(lStr, leftW) + cDim.Sprint(sep) + rStr + "\n")
		}
		return out.String()
	}

	// Stack layout.
	if totalW < 64 {
		totalW = 64
	}
	out.WriteString(cDim.Sprint(strings.Repeat("─", totalW)))
	out.WriteByte('\n')
	leftTitle := "Shared (iplark vs lite)"
	if res.Summary.Mode == modeIPLark {
		leftTitle = "Shared Fields (iplark)"
	}
	out.WriteString(cHdr.Sprint(leftTitle) + "\n")
	for _, ln := range buildSharedLines(res, totalW, opts.DiffOnly) {
		out.WriteString(ln.styled)
		out.WriteByte('\n')
	}

	out.WriteByte('\n')
	out.WriteString(cDim.Sprint(strings.Repeat("─", totalW)))
	out.WriteByte('\n')
	out.WriteString(cHdr.Sprint("iplark Only") + "\n")
	for _, ln := range buildIPLarkOnlyLines(res, totalW, opts.Lang) {
		out.WriteString(ln.styled)
		out.WriteByte('\n')
	}
	return out.String()
}

func displayVal(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}

func buildSharedLines(res *CompareResult, width int, diffOnly bool) []styledLine {
	cField := color.New(color.FgCyan)
	cDim := color.New(color.Faint)
	cEq := color.New(color.FgGreen, color.Faint)
	cNorm := color.New(color.FgGreen)
	cSoft := color.New(color.FgYellow, color.Bold)
	cHard := color.New(color.FgRed, color.Bold)
	cErr := color.New(color.FgRed)
	cHdrCol := color.New(color.Faint, color.Underline)

	lines := make([]styledLine, 0, 12)

	// Show source errors cleanly at top of Shared section.
	if e := res.Summary.Errors[modeIPLark]; e != "" {
		msg := truncatePlain("iplark error: "+e, width)
		lines = append(lines, styledLine{plain: msg, styled: cErr.Sprint(msg)})
	}
	if e := res.Summary.Errors[modeLite]; e != "" {
		msg := truncatePlain("lite error: "+e, width)
		lines = append(lines, styledLine{plain: msg, styled: cErr.Sprint(msg)})
	}

	fieldW := 14
	singleSource := res.Summary.Mode == modeIPLark || res.Summary.Mode == modeLite

	if singleSource {
		valW := width - fieldW - 4
		if valW < 10 {
			valW = 10
		}
		srcName := "iplark"
		if res.Summary.Mode == modeLite {
			srcName = "lite"
		}
		hdrPlain := fmt.Sprintf("  %s  %s", padRightStyled("field", fieldW), truncatePlain(srcName, valW))
		lines = append(lines, styledLine{plain: hdrPlain, styled: cHdrCol.Sprint(hdrPlain)})
		for _, f := range res.Shared.List() {
			if diffOnly {
				continue
			}
			val := f.IPLark
			if res.Summary.Mode == modeLite {
				val = f.Lite
			}
			vText := truncatePlain(displayVal(val), valW)
			plain := fmt.Sprintf("• %s  %s", padRightStyled(f.Field, fieldW), vText)
			styled := fmt.Sprintf("%s %s  %s", cDim.Sprint("•"), cField.Sprint(padRightStyled(f.Field, fieldW)), vText)
			lines = append(lines, styledLine{plain: plain, styled: styled})
		}
		return lines
	}

	// Dual-source table: glyph(1) + sp(1) + field(14) + sp(1) + valA + sp(2) + valB.
	avail := width - (1 + 1 + fieldW + 1 + 2)
	if avail < 16 {
		avail = 16
	}
	valW2 := avail / 2
	valW1 := avail - valW2

	hdrPlain := fmt.Sprintf("  %s %s  %s",
		padRightStyled("field", fieldW),
		padRightStyled(truncatePlain("iplark", valW1), valW1),
		truncatePlain("lite", valW2),
	)
	lines = append(lines, styledLine{plain: hdrPlain, styled: cHdrCol.Sprint(hdrPlain)})

	shown := 0
	for _, f := range res.Shared.List() {
		isMatched := f.Match != nil && *f.Match
		if diffOnly && isMatched {
			continue
		}
		shown++

		glyph := "•"
		var glyphStyled, nameStyled, v1Styled, v2Styled string
		v1 := truncatePlain(displayVal(f.IPLark), valW1)
		v2 := truncatePlain(displayVal(f.Lite), valW2)
		v1Padded := padRightStyled(v1, valW1)

		switch f.Severity {
		case severityMatch:
			glyph = "="
			glyphStyled = cEq.Sprint(glyph)
			nameStyled = cDim.Sprint(padRightStyled(f.Field, fieldW))
			v1Styled = cDim.Sprint(v1Padded)
			v2Styled = cDim.Sprint(v2)
		case severityNormalized:
			glyph = "≈"
			glyphStyled = cNorm.Sprint(glyph)
			nameStyled = cField.Sprint(padRightStyled(f.Field, fieldW))
			v1Styled = v1Padded
			v2Styled = v2
		case severitySoftDiff:
			glyph = "~"
			glyphStyled = cSoft.Sprint(glyph)
			nameStyled = cSoft.Sprint(padRightStyled(f.Field, fieldW))
			v1Styled = cSoft.Sprint(v1Padded)
			v2Styled = cSoft.Sprint(v2)
		case severityHardDiff:
			glyph = "≠"
			glyphStyled = cHard.Sprint(glyph)
			nameStyled = cHard.Sprint(padRightStyled(f.Field, fieldW))
			v1Styled = cHard.Sprint(v1Padded)
			v2Styled = cHard.Sprint(v2)
		default:
			glyphStyled = cDim.Sprint(glyph)
			nameStyled = cField.Sprint(padRightStyled(f.Field, fieldW))
			v1Styled = v1Padded
			v2Styled = v2
		}

		plain := fmt.Sprintf("%s %s %s  %s", glyph, padRightStyled(f.Field, fieldW), v1Padded, v2)
		styled := fmt.Sprintf("%s %s %s  %s", glyphStyled, nameStyled, v1Styled, v2Styled)
		lines = append(lines, styledLine{plain: plain, styled: styled})
	}

	if diffOnly && shown == 0 {
		msg := fmt.Sprintf("(all %d shared fields match)", res.Summary.Compared)
		if res.Summary.Compared == 0 {
			msg = "(no comparison available)"
		}
		lines = append(lines, styledLine{plain: msg, styled: cEq.Sprint(msg)})
	}

	return lines
}

func joinNonEmpty(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, " / ")
}

func buildIPLarkOnlyLines(res *CompareResult, width int, lang string) []styledLine {
	cLbl := color.New(color.FgCyan)
	cDim := color.New(color.Faint)
	cSec := color.New(color.Bold, color.FgWhite)
	cRed := color.New(color.FgRed, color.Bold)
	cYel := color.New(color.FgYellow, color.Bold)
	cOk := color.New(color.FgGreen, color.Faint)
	cErr := color.New(color.FgRed)

	if res.IPLarkOnly == nil {
		msg := "(unavailable)"
		if e := res.Summary.Errors[modeIPLark]; e != "" {
			msg = truncatePlain("unavailable: "+e, width)
		}
		return []styledLine{{plain: msg, styled: cErr.Sprint(msg)}}
	}

	only := res.IPLarkOnly
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" {
		lang = langBoth
	}

	lblW := 9
	valW := width - lblW - 1
	if valW < 12 {
		valW = 12
	}

	addKV := func(lines []styledLine, label, val string) []styledLine {
		v := truncatePlain(displayVal(val), valW)
		plain := fmt.Sprintf("%s %s", padRightStyled(label, lblW), v)
		styled := fmt.Sprintf("%s %s", cLbl.Sprint(padRightStyled(label, lblW)), v)
		return append(lines, styledLine{plain: plain, styled: styled})
	}

	fmtBool := func(v bool, severe bool) string {
		if v {
			if severe {
				return cRed.Sprint("true")
			}
			return cYel.Sprint("true")
		}
		return cOk.Sprint("false")
	}

	addBoolPair := func(lines []styledLine, k1 string, v1, s1 bool, k2 string, v2, s2 bool) []styledLine {
		kW := 11
		vW := 7
		if k2 == "" {
			plain := fmt.Sprintf("%s %v", padRightStyled(k1, kW), v1)
			styled := fmt.Sprintf("%s %s", cLbl.Sprint(padRightStyled(k1, kW)), fmtBool(v1, s1))
			return append(lines, styledLine{plain: plain, styled: styled})
		}
		v1Plain := fmt.Sprintf("%v", v1)
		v2Plain := fmt.Sprintf("%v", v2)
		plain := fmt.Sprintf("%s %s  %s %s",
			padRightStyled(k1, kW),
			padRightStyled(v1Plain, vW),
			padRightStyled(k2, kW),
			v2Plain,
		)
		styled := fmt.Sprintf("%s %s  %s %s",
			cLbl.Sprint(padRightStyled(k1, kW)),
			padRightStyled(fmtBool(v1, s1), vW),
			cLbl.Sprint(padRightStyled(k2, kW)),
			fmtBool(v2, s2),
		)
		if displayWidth(plain) > width {
			lines = append(lines, styledLine{
				plain:  fmt.Sprintf("%s %v", padRightStyled(k1, kW), v1),
				styled: fmt.Sprintf("%s %s", cLbl.Sprint(padRightStyled(k1, kW)), fmtBool(v1, s1)),
			})
			return append(lines, styledLine{
				plain:  fmt.Sprintf("%s %v", padRightStyled(k2, kW), v2),
				styled: fmt.Sprintf("%s %s", cLbl.Sprint(padRightStyled(k2, kW)), fmtBool(v2, s2)),
			})
		}
		return append(lines, styledLine{plain: plain, styled: styled})
	}

	lines := make([]styledLine, 0, 14)

	// Geo section.
	geo := only.Geo
	lines = append(lines, styledLine{plain: "[Geo]", styled: cSec.Sprint("[Geo]")})
	if lang == langZH || lang == langBoth {
		zhTop := joinNonEmpty(geo.Continent, geo.Country)
		if zhTop != "" {
			lines = addKV(lines, "ZH Geo", zhTop)
		}
		zhLoc := joinNonEmpty(geo.Region, geo.City, geo.District)
		lines = addKV(lines, "ZH Loc", zhLoc)
	}
	if lang == langEN || lang == langBoth {
		enLoc := joinNonEmpty(geo.RegionEn, geo.CityEn, geo.DistrictEn)
		lines = addKV(lines, "EN Loc", enLoc)
	}
	coord := ""
	if geo.Latitude != "" || geo.Longitude != "" {
		coord = strings.TrimSpace(geo.Latitude) + ", " + strings.TrimSpace(geo.Longitude)
	}
	lines = addKV(lines, "Coord", coord)
	lines = addKV(lines, "Timezone", geo.Timezone)
	lines = addKV(lines, "RIR", fmt.Sprintf("%s  |  Anycast: %v", displayVal(geo.RIR), geo.IsAnycast))

	// Network section.
	lines = append(lines, styledLine{plain: "[Network]", styled: cSec.Sprint("[Network]")})
	lines = addKV(lines, "ISP", only.Network.ISP)
	if lang != langEN && only.Network.Org != "" {
		lines = addKV(lines, "Org", only.Network.Org)
	}
	if only.Network.Carrier != "" {
		lines = addKV(lines, "Carrier", only.Network.Carrier)
	} else {
		lines = append(lines, styledLine{
			plain:  fmt.Sprintf("%s -", padRightStyled("Carrier", lblW)),
			styled: fmt.Sprintf("%s %s", cLbl.Sprint(padRightStyled("Carrier", lblW)), cDim.Sprint("-")),
		})
	}

	// Privacy / Proxy / Threat section.
	lines = append(lines, styledLine{plain: "[Privacy & Risk]", styled: cSec.Sprint("[Privacy & Risk]")})
	lines = addKV(lines, "Type", only.Privacy.Type)
	lines = addBoolPair(lines, "datacenter", only.Privacy.IsDatacenter, false, "proxy", only.ProxyIntelligence.IsProxy, true)
	lines = addBoolPair(lines, "anonymous", only.Privacy.IsAnonymous, true, "relay", only.Privacy.IsRelay, false)
	lines = addBoolPair(lines, "tor", only.Privacy.IsTor, true, "known_bot", only.Privacy.IsKnownBot, true)
	lines = addBoolPair(lines, "threat", only.ThreatIntelligence.IsThreat, true, "", false, false)

	return lines
}
