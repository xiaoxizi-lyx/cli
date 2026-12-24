package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ipinfo/cli/lib/complete"
	"github.com/ipinfo/cli/lib/complete/predict"
	"github.com/spf13/pflag"
)

var completionsConfig = &complete.Command{
	Flags: map[string]complete.Predictor{
		"-h":     predict.Nothing,
		"--help": predict.Nothing,
	},
}

func printHelpConfig() {
	fmt.Printf(
		`Usage: %s config [<key>=<value>...]

Description:
  Change the configurations.

Examples:
  $ %[1]s config cache=disable
  $ %[1]s config lang=zh layout=side concurrency=8
  $ %[1]s config iplark_token=<tok> token=<ipinfo_tok>

Options:
  --help, -h
    show help.

Configurations:
  cache=<enable | disable>
    Control whether the cache is enabled or disabled.
  default_mode=<compare | iplark | lite>
    Default lookup mode.
  lang=<both | zh | en>
    Default location language for the iplark-only block.
  layout=<auto | side | stack>
    Default pretty layout.
  concurrency=<n>
    Default max concurrent lookups in bulk mode.
  iplark_base_url=<url>
    iplark Worker base URL (required unless env IPLARK_API_URL is set).
  ipinfo_lite_base_url=<url>
    Override IPinfo Lite base URL (env: IPINFO_LITE_URL).
  iplark_token=<tok>
    Save an iplark API token in config.json (env: IPLARK_KEY).
  token=<tok>
    Save an IPinfo Lite API token (env: IPINFO_KEY or IPINFO_TOKEN).
    Stored in the system keychain when available, otherwise config.json.
`, progBase)
}

func cmdConfig() error {
	var fHelp bool

	pflag.BoolVarP(&fHelp, "help", "h", false, "show help.")
	pflag.Parse()

	args := pflag.Args()[1:]
	if fHelp || len(args) < 1 {
		printHelpConfig()
		return nil
	}

	for _, arg := range args {
		configStr := strings.SplitN(arg, "=", 2)
		key := strings.ToLower(configStr[0])
		if len(configStr) != 2 {
			return fmt.Errorf("err: no value provided for key %s", key)
		}
		rawVal := configStr[1]
		val := strings.ToLower(strings.TrimSpace(rawVal))

		switch key {
		case "cache":
			switch val {
			case "enable":
				gConfig.CacheEnabled = true
			case "disable":
				gConfig.CacheEnabled = false
			default:
				return fmt.Errorf("err: invalid value %s; cache must be 'enable' or 'disable'", val)
			}
		case "default_mode":
			switch val {
			case modeCompare, modeIPLark, modeLite:
				gConfig.DefaultMode = val
			default:
				return fmt.Errorf("err: invalid value %s; default_mode must be compare, iplark, or lite", val)
			}
		case "lang":
			switch val {
			case langBoth, langZH, langEN:
				gConfig.Lang = val
			default:
				return fmt.Errorf("err: invalid value %s; lang must be both, zh, or en", val)
			}
		case "layout":
			switch val {
			case layoutAuto, layoutSide, layoutStack:
				gConfig.Layout = val
			default:
				return fmt.Errorf("err: invalid value %s; layout must be auto, side, or stack", val)
			}
		case "concurrency":
			n, err := strconv.Atoi(val)
			if err != nil || n < 1 {
				return fmt.Errorf("err: invalid value %s; concurrency must be a positive integer", val)
			}
			gConfig.Concurrency = n
		case "iplark_base_url":
			gConfig.IPLarkBaseURL = strings.TrimRight(strings.TrimSpace(rawVal), "/")
		case "ipinfo_lite_base_url":
			gConfig.IPInfoLiteBaseURL = strings.TrimRight(strings.TrimSpace(rawVal), "/")
		case "iplark_token":
			gConfig.IPLarkToken = strings.TrimSpace(rawVal)
		case "token":
			if err := saveToken(strings.TrimSpace(rawVal), false); err != nil {
				return err
			}
		default:
			return fmt.Errorf("err: invalid key argument %s", configStr[0])
		}
	}

	if err := SaveConfig(gConfig); err != nil {
		return err
	}

	return nil
}

func saveToken(tok string, insecure bool) error {
	_, _, err := storeToken(tok, insecure)
	return err
}
