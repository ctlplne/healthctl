// Command medpack validates a staged formulary table without activating it.
package main

import (
	"fmt"
	"os"

	"github.com/ctlplne/healthctl/internal/medicines"
)

func run(args []string) error {
	usage := fmt.Errorf("usage: medpack [cdci|onc] metadata.json export.csv new-pack.json OR medpack dailymed metadata.json mapping.csv label.xml new-pack.json")
	profile := "local"
	if len(args) != 3 {
		if len(args) == 4 && (args[0] == "cdci" || args[0] == "onc") || len(args) == 5 && args[0] == "dailymed" {
			profile, args = args[0], args[1:]
		} else {
			return usage
		}
	}
	meta, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer meta.Close()
	table, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer table.Close()
	var out []byte
	switch profile {
	case "cdci":
		out, err = medicines.ImportCDCI(meta, table)
	case "onc":
		out, err = medicines.ImportONC(meta, table)
	case "dailymed":
		label, openErr := os.Open(args[2])
		if openErr != nil {
			return openErr
		}
		defer label.Close()
		out, err = medicines.ImportDailyMed(meta, table, label)
	default:
		out, err = medicines.Import(meta, table)
	}
	if err != nil {
		return err
	}
	dest := args[len(args)-1]
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = file.Write(out); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(dest)
	}
	return err
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
