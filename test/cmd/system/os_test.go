package system_test

import (
	_ "gowa/cmd/system"
	"strings"
	"testing"

	"gowa/internal/command"
	"gowa/internal/util"
)

func TestOSCommandRegistered(t *testing.T) {
	for _, name := range []string{"os", "infoserver", "server"} {
		cmd, ok := command.Find(name)
		if !ok || cmd == nil {
			t.Fatalf("command %q not registered", name)
		}
		if cmd.Categ != "system" {
			t.Fatalf("command %q category = %q, want system", name, cmd.Categ)
		}
	}
}

func TestDetailedSystemReportSections(t *testing.T) {
	report := util.GetDetailedSystemReport()
	for _, want := range []string{"Server Information", "*System*", "*CPU & GPU*", "*Processor:*", "*GPU:*", "*Memory*", "*RAM:*", "*Storage*", "*Hostname:*", "*Bot Runtime*"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
}
