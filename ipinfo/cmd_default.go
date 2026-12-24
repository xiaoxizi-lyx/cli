package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ipinfo/cli/lib"
	"github.com/ipinfo/cli/lib/iputil"
	"github.com/spf13/pflag"
)

func buildDefaultHelp() string {
	return fmt.Sprintf(
		`Usage: %s <cmd> [<opts>] [<args>]

Commands:
  <ip>        look up and compare an IP across iplark and IPinfo Lite, e.g. 8.8.8.8.
  <domain>    resolve a domain and compare its IP across both sources.
  myip        detect your IP via IPinfo Lite (/lite/me) and compare with iplark.
  bulk        compare multiple IPs concurrently (IP/CIDR/range/file/stdin).
  prips       print IP list from CIDR or range.
  grepip      grep for IPs matching criteria from any source.
  matchip     print the overlapping IPs and subnets.
  grepdomain  grep for domains matching criteria from any source.
  cidr2range  convert CIDRs to IP ranges.
  cidr2ip     convert CIDRs to individual IPs within those CIDRs.
  range2cidr  convert IP ranges to CIDRs.
  range2ip    convert IP ranges to individual IPs within those ranges.
  randip      generate random IPs.
  splitcidr   split a larger CIDR into smaller CIDRs.
  mmdb        read, import and export mmdb files.
  calc        evaluate a mathematical expression that may contain IP addresses.
  tool        misc. tools related to IPs, IP ranges and CIDRs.
  cache       manage the local cache.
  config      manage the config.
  logout      delete stored API tokens.
  completion  install or output shell auto-completion script.
  version     show current version.

%s  Misc:
    --concurrency <n>
      max concurrent IP lookups for bulk/stdin mode (default: %d).
    --version, -v
      show binary release number.
`, progBase, lookupOptionsHelp(), defaultConcurrency)
}

func printHelpDefault() {
	fmt.Print(buildDefaultHelp())
}

func cmdDefault() error {
	var f lookupFlags
	var fVsn bool

	registerLookupFlags(&f, false, false, true, true)
	pflag.BoolVarP(&fVsn, "version", "v", false, "print binary release number.")
	pflag.BoolVarP(&fHelp, "", "h", false, "show help.")
	pflag.BoolVar(&fHelpDetailed, "help", false, "show detailed help.")
	pflag.Parse()

	if err := f.normalizeAndValidate(); err != nil {
		return err
	}

	if fHelp {
		printHelpDefault()
		return nil
	}
	if fHelpDetailed {
		helpText := buildDefaultHelp()
		lib.HelpDetailed(helpText, printHelpDefault)
		return nil
	}
	if fVsn {
		fmt.Println(version)
		return nil
	}

	args := pflag.Args()
	if len(args) != 0 && args[0] != "-" {
		fmt.Fprintf(os.Stderr, "err: \"%s\" is not a command.\n\n", os.Args[1])
		printHelpDefault()
		return nil
	}

	stat, _ := os.Stdin.Stat()
	if (stat.Mode() & os.ModeCharDevice) != 0 {
		printHelpDefault()
		return nil
	}

	ips := iputil.IPListFromStdin()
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
