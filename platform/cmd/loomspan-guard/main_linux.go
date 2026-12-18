package main

import (
	"errors"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"os"
)

func main() {
	var e error
	if len(os.Args) == 1 {
		e = engineguard.CNI(os.Getenv("CNI_COMMAND"))
	} else if len(os.Args) == 4 && os.Args[1] == "prepare" && os.Getenv("CNI_COMMAND") == "" {
		e = engineguard.Prepare(os.Args[2], os.Args[3])
	} else {
		e = errors.New("usage: loomspan-guard prepare NETWORK.json SHA256")
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
