package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/ipinfo/cli/lib/complete"
	"github.com/ipinfo/cli/lib/complete/predict"
	"github.com/spf13/pflag"
)

var completionsLogout = &complete.Command{
	Flags: map[string]complete.Predictor{
		"-h":     predict.Nothing,
		"--help": predict.Nothing,
	},
}

func printHelpLogout() {
	fmt.Printf(
		`Usage: %s logout [<opts>]

Options:
  --help, -h
    show help.
`, progBase)
}

func activeTokenEnvVars() []string {
	vars := make([]string, 0, 3)
	for _, k := range []string{iplarkKeyEnvVar, ipinfoKeyEnvVar, tokenEnvVar} {
		if os.Getenv(k) != "" {
			vars = append(vars, k)
		}
	}
	return vars
}

func cmdLogout() error {
	pflag.BoolVarP(&fHelp, "help", "h", false, "show help.")
	pflag.Parse()

	if fHelp {
		printHelpLogout()
		return nil
	}

	envVars := activeTokenEnvVars()
	hasStored := storedTokenSource() != tokenSourceNone || gConfig.IPLarkToken != ""

	if !hasStored {
		if len(envVars) > 0 {
			fmt.Printf("not logged in; environment variables still active: %s\n", strings.Join(envVars, ", "))
			return nil
		}
		fmt.Println("not logged in")
		return nil
	}

	if err := deleteToken(); err != nil {
		return err
	}

	fmt.Println("logged out")
	if len(envVars) > 0 {
		fmt.Printf("environment variables still active: %s\n", strings.Join(envVars, ", "))
	}

	return nil
}
