package main

import (
	"context"
	"fmt"
	"net"

	"github.com/ipinfo/cli/lib/complete"
	"github.com/spf13/pflag"
)

var completionsIP = &complete.Command{
	Flags: commonLookupCompletions(false),
}

func printHelpIP(ipStr string) {
	fmt.Printf(
		"Usage: %s %s [<opts>]\n\n%s",
		progBase, ipStr, lookupOptionsHelp(),
	)
}

func cmdIP(ipStr string) error {
	var f lookupFlags
	registerLookupFlags(&f, false, true, false, false)
	pflag.BoolVarP(&fHelp, "help", "h", false, "show help.")
	pflag.Parse()

	if fHelp {
		printHelpIP(ipStr)
		return nil
	}
	if err := f.normalizeAndValidate(); err != nil {
		return err
	}

	ip := net.ParseIP(ipStr)
	if ip == nil {
		return fmt.Errorf("invalid IP address: %s", ipStr)
	}

	client, err := prepareDualClient(f.tokenFlags())
	if err != nil {
		return err
	}
	defer client.Close()

	cmp, raw := client.LookupIP(context.Background(), ip, f.Only)
	if err := outputSingleResult(cmp, raw, &f); err != nil {
		return err
	}
	if allRequestedFailed(cmp) {
		return fmt.Errorf("all requested sources failed for %s", ip.String())
	}
	return nil
}
