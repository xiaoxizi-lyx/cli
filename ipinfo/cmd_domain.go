package main

import (
	"context"
	"fmt"
	"net"

	"github.com/spf13/pflag"
)

func cmdDomain(domainStr string) error {
	var f lookupFlags
	registerLookupFlags(&f, false, true, false, false)
	pflag.BoolVarP(&fHelp, "help", "h", false, "show help.")
	pflag.Parse()

	if fHelp {
		printHelpIP(domainStr)
		return nil
	}
	if err := f.normalizeAndValidate(); err != nil {
		return err
	}

	ips, err := net.LookupIP(domainStr)
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		return fmt.Errorf("no IP addresses found for %s", domainStr)
	}
	ip := ips[0]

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
		return fmt.Errorf("all requested sources failed for %s (%s)", domainStr, ip.String())
	}
	return nil
}
