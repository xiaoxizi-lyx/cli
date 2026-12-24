package main

import (
	"context"
	"fmt"
	"net"

	"github.com/ipinfo/cli/lib/complete"
	"github.com/ipinfo/cli/lib/iputil"
	"github.com/spf13/pflag"
)

var completionsBulk = &complete.Command{
	Flags: commonLookupCompletions(false),
}

func printHelpBulk() {
	fmt.Printf(
		`Usage: %s bulk [<opts>] <ip | ip-range | cidr | filepath | ->

Description:
  Accepts IPs, IP ranges, CIDRs, file paths, or stdin (when no args are given
  or '-' is passed). Runs bounded concurrent dual-source lookups against iplark
  and IPinfo Lite.

Examples:
  $ %[1]s bulk 8.8.8.8 1.1.1.1
  $ %[1]s bulk -c 8.8.8.8 1.1.1.1
  $ %[1]s prips 8.8.8.0/30 | %[1]s bulk --concurrency 4

Options (bulk):
    --concurrency <n>
      max concurrent IP lookups (default: %d).

%s`, progBase, defaultConcurrency, lookupOptionsHelp())
}

// ipListFromBulkArgs avoids blocking on an open non-TTY stdin pipe when
// explicit IP/CIDR/file arguments are passed without '-'.
func ipListFromBulkArgs(inputs []string) ([]net.IP, error) {
	readStdin := len(inputs) == 0
	filtered := make([]string, 0, len(inputs))
	for _, arg := range inputs {
		if arg == "-" {
			readStdin = true
			continue
		}
		filtered = append(filtered, arg)
	}

	var ips []net.IP
	op := func(input string, inputType iputil.INPUT_TYPE) error {
		switch inputType {
		case iputil.INPUT_TYPE_IP:
			if ip := net.ParseIP(input); ip != nil {
				ips = append(ips, ip)
			}
		case iputil.INPUT_TYPE_IP_RANGE:
			r, err := iputil.IPListFromRangeStr(input)
			if err != nil {
				return err
			}
			ips = append(ips, r...)
		case iputil.INPUT_TYPE_CIDR:
			r, err := iputil.IPListFromCIDR(input)
			if err != nil {
				return err
			}
			ips = append(ips, r...)
		}
		return nil
	}

	if err := iputil.GetInputFrom(filtered, readStdin, true, op); err != nil {
		return nil, err
	}
	return ips, nil
}

func cmdBulk() error {
	var f lookupFlags
	registerLookupFlags(&f, false, false, true, true)
	pflag.BoolVarP(&fHelp, "help", "h", false, "show help.")
	pflag.Parse()

	if fHelp {
		printHelpBulk()
		return nil
	}
	if err := f.normalizeAndValidate(); err != nil {
		return err
	}

	ips, err := ipListFromBulkArgs(pflag.Args()[1:])
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		fmt.Println("no input ips")
		return nil
	}

	client, err := prepareDualClient(f.tokenFlags())
	if err != nil {
		return err
	}
	defer client.Close()

	cmpMap, rawMap, order := client.LookupBulk(context.Background(), ips, f.Only, f.Concurrency)
	return outputBulkResult(cmpMap, rawMap, order, &f)
}
