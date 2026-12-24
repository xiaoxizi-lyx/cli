package main

import (
	"context"
	"fmt"

	"github.com/ipinfo/cli/lib/complete"
	"github.com/spf13/pflag"
)

var completionsMyIP = &complete.Command{
	Flags: commonLookupCompletions(true),
}

func printHelpMyIP() {
	fmt.Printf(
		"Usage: %s myip [<opts>]\n\nDescription:\n  Detect your public IP via IPinfo Lite (/lite/me), then compare with iplark.\n\n%s",
		progBase, lookupOptionsHelp(),
	)
}

func cmdMyIP() error {
	var f lookupFlags
	registerLookupFlags(&f, true, true, false, false)
	pflag.BoolVarP(&fHelp, "help", "h", false, "show help.")
	pflag.Parse()

	if fHelp {
		printHelpMyIP()
		return nil
	}
	if err := f.normalizeAndValidate(); err != nil {
		return err
	}

	client, err := prepareDualClient(f.tokenFlags())
	if err != nil {
		return err
	}
	defer client.Close()

	cmp, raw, err := client.LookupMyIP(context.Background(), f.Only)
	if err != nil {
		return err
	}
	if err := outputSingleResult(cmp, raw, &f); err != nil {
		return err
	}
	if allRequestedFailed(cmp) {
		return fmt.Errorf("all requested sources failed for %s", cmp.Summary.IP)
	}
	return nil
}
