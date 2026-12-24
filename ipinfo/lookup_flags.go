package main

import (
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/ipinfo/cli/lib/complete"
	"github.com/ipinfo/cli/lib/complete/predict"
	"github.com/spf13/pflag"
)

type lookupFlags struct {
	Token       string
	IPLarkToken string
	LiteToken   string
	Only        string
	DiffOnly    bool
	Lang        string
	Layout      string
	Raw         bool
	Concurrency int
	Field       []string
	Pretty      bool
	JSON        bool
	CSV         bool
	YAML        bool
}

func commonLookupCompletions(includeMyIP bool) map[string]complete.Predictor {
	m := map[string]complete.Predictor{
		"-t":             predict.Nothing,
		"--token":        predict.Nothing,
		"--iplark-token": predict.Nothing,
		"--ipinfo-token": predict.Nothing,
		"--only":         predict.Set([]string{modeCompare, modeIPLark, modeLite}),
		"--diff-only":    predict.Nothing,
		"--lang":         predict.Set([]string{langBoth, langZH, langEN}),
		"--layout":       predict.Set([]string{layoutAuto, layoutSide, layoutStack}),
		"--raw":          predict.Nothing,
		"--nocache":      predict.Nothing,
		"--nocolor":      predict.Nothing,
		"-f":             predict.Set(compareFields),
		"--field":        predict.Set(compareFields),
		"-p":             predict.Nothing,
		"--pretty":       predict.Nothing,
		"-j":             predict.Nothing,
		"--json":         predict.Nothing,
		"-c":             predict.Nothing,
		"--csv":          predict.Nothing,
		"-y":             predict.Nothing,
		"--yaml":         predict.Nothing,
		"-h":             predict.Nothing,
		"--help":         predict.Nothing,
	}
	if !includeMyIP {
		m["--concurrency"] = predict.Nothing
	}
	return m
}

func registerLookupFlags(f *lookupFlags, defaultNoCache, defaultPretty, defaultJSON, withConcurrency bool) {
	defMode := strings.ToLower(strings.TrimSpace(gConfig.DefaultMode))
	if defMode == "" {
		defMode = modeCompare
	}
	defLang := strings.ToLower(strings.TrimSpace(gConfig.Lang))
	if defLang == "" {
		defLang = langBoth
	}
	defLayout := strings.ToLower(strings.TrimSpace(gConfig.Layout))
	if defLayout == "" {
		defLayout = layoutAuto
	}
	defConc := gConfig.Concurrency
	if defConc < 1 {
		defConc = defaultConcurrency
	}

	pflag.StringVarP(&f.Token, "token", "t", "", "token shorthand (active --only source, or iplark in compare mode).")
	pflag.StringVar(&f.IPLarkToken, "iplark-token", "", "API token for iplark.")
	pflag.StringVar(&f.LiteToken, "ipinfo-token", "", "API token for IPinfo Lite.")
	pflag.StringVar(&f.Only, "only", defMode, "query mode: compare | iplark | lite.")
	pflag.BoolVar(&f.DiffOnly, "diff-only", false, "show only mismatched shared fields in pretty mode.")
	pflag.StringVar(&f.Lang, "lang", defLang, "location language for iplark-only block: both | zh | en.")
	pflag.StringVar(&f.Layout, "layout", defLayout, "pretty layout: auto | side | stack.")
	pflag.BoolVar(&f.Raw, "raw", false, "output raw upstream JSON/YAML payloads.")
	if withConcurrency {
		pflag.IntVar(&f.Concurrency, "concurrency", defConc, "max concurrent IP lookups for bulk mode.")
	} else {
		f.Concurrency = defConc
	}
	pflag.BoolVar(&fNoCache, "nocache", defaultNoCache, "disable the cache.")
	pflag.StringSliceVarP(&f.Field, "field", "f", nil, "specific field(s) to output.")
	pflag.BoolVarP(&f.Pretty, "pretty", "p", defaultPretty, "output pretty format.")
	pflag.BoolVarP(&f.JSON, "json", "j", defaultJSON, "output JSON format.")
	pflag.BoolVarP(&f.CSV, "csv", "c", false, "output CSV format.")
	pflag.BoolVarP(&f.YAML, "yaml", "y", false, "output YAML format.")
	pflag.BoolVar(&fNoColor, "nocolor", false, "disable colored output.")
}

func (f *lookupFlags) normalizeAndValidate() error {
	if fNoColor {
		color.NoColor = true
	}

	f.Only = strings.ToLower(strings.TrimSpace(f.Only))
	switch f.Only {
	case "", "both":
		f.Only = modeCompare
	case modeCompare, modeIPLark, modeLite:
	default:
		return fmt.Errorf("invalid --only value %q; expected compare, iplark, or lite", f.Only)
	}

	f.Lang = strings.ToLower(strings.TrimSpace(f.Lang))
	switch f.Lang {
	case "":
		f.Lang = langBoth
	case langBoth, langZH, langEN:
	default:
		return fmt.Errorf("invalid --lang value %q; expected both, zh, or en", f.Lang)
	}

	f.Layout = strings.ToLower(strings.TrimSpace(f.Layout))
	switch f.Layout {
	case "":
		f.Layout = layoutAuto
	case layoutAuto, layoutSide, layoutStack:
	default:
		return fmt.Errorf("invalid --layout value %q; expected auto, side, or stack", f.Layout)
	}

	if f.Concurrency < 1 {
		f.Concurrency = defaultConcurrency
	}
	return nil
}

func (f *lookupFlags) tokenFlags() TokenFlags {
	return TokenFlags{
		Token:       f.Token,
		IPLarkToken: f.IPLarkToken,
		LiteToken:   f.LiteToken,
		Mode:        f.Only,
	}
}

func outputSingleResult(cmp *CompareResult, raw *RawCompareResult, f *lookupFlags) error {
	if len(f.Field) > 0 {
		return outputFieldBatchCompare(
			map[string]*CompareResult{cmp.Summary.IP: cmp},
			[]string{cmp.Summary.IP},
			f.Field,
			false,
			false,
		)
	}
	if f.Raw {
		if f.YAML {
			return outputYAML(raw)
		}
		return outputJSON(raw)
	}
	if f.CSV {
		return outputCSVCompare(cmp)
	}
	if f.YAML {
		return outputYAML(cmp)
	}
	if f.JSON {
		return outputJSON(cmp)
	}
	fmt.Print(renderCompare(cmp, renderOptions{
		Lang:     f.Lang,
		Layout:   f.Layout,
		DiffOnly: f.DiffOnly,
	}))
	return nil
}

func outputBulkResult(
	cmpMap map[string]*CompareResult,
	rawMap map[string]*RawCompareResult,
	order []string,
	f *lookupFlags,
) error {
	if len(f.Field) > 0 {
		return outputFieldBatchCompare(cmpMap, order, f.Field, true, true)
	}
	if f.Raw {
		if f.YAML {
			return outputYAML(rawMap)
		}
		return outputJSON(rawMap)
	}
	if f.CSV {
		return outputCSVBatchCompare(cmpMap, order)
	}
	if f.YAML {
		return outputYAML(cmpMap)
	}
	prettyFlag := pflag.Lookup("pretty")
	jsonFlag := pflag.Lookup("json")
	if prettyFlag != nil && prettyFlag.Changed && f.Pretty && (jsonFlag == nil || !jsonFlag.Changed) {
		opts := renderOptions{
			Lang:     f.Lang,
			Layout:   f.Layout,
			DiffOnly: f.DiffOnly,
		}
		for i, ip := range order {
			if i > 0 {
				fmt.Println()
			}
			if res := cmpMap[ip]; res != nil {
				fmt.Print(renderCompare(res, opts))
			}
		}
		return nil
	}
	return outputJSON(cmpMap)
}

func lookupOptionsHelp() string {
	return `Options:
  Query:
    --only <mode>
      compare (default) | iplark | lite.
    --iplark-token <tok>
      API token for iplark (env: IPLARK_KEY; endpoint env: IPLARK_API_URL).
    --ipinfo-token <tok>
      API token for IPinfo Lite (env: IPINFO_KEY or IPINFO_TOKEN).
    --token <tok>, -t <tok>
      token shorthand (active --only source, or iplark in compare mode).
    --nocache
      do not use the local cache.
    --help, -h
      show help.

  Display:
    --layout <layout>
      auto (default, side-by-side when terminal width >= 110) | side | stack.
    --lang <lang>
      location language for iplark-only block: both (default) | zh | en.
    --diff-only
      show only mismatched shared fields in pretty mode.
    --field <field>, -f <field>
      lookup only specific fields (comma-separated), e.g. 'shared.country_code.match,iplark_only.threat_intelligence.is_threat'.
    --nocolor
      disable colored output.

  Formats:
    --pretty, -p
      output pretty comparison format.
    --json, -j
      output JSON format.
    --csv, -c
      output CSV format.
    --yaml, -y
      output YAML format.
    --raw
      output raw upstream API JSON/YAML payloads.
`
}
