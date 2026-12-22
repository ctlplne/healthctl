package ehr

import (
	"strings"
	"testing"
	"time"
)

func TestTestModeORU(t *testing.T) {
	const msg = `MSH|^~\&|LAB|SYNTH|HEALTHCTL|LOCAL|20260203140500+0000||ORU^R01^ORU_R01|MSG-01|T|2.5.1
PID|1||SYN-001^^^LOCAL^MR||Ivy^Fictional||19840516
OBR|1||ORDER-01|PANEL^Test panel^L|||20260203121500+0000
OBX|1|NM|EX01^Example marker^L||12.5|mg/dL|10-12|H|||F`
	parse := func(raw string) (LabResult, error) { return ParseORU(raw, "SYN-001", "Fictional Ivy", 1984) }
	for _, sep := range []string{"\n", "\r", "\r\n"} {
		v, err := parse(strings.ReplaceAll(msg, "\n", sep) + sep)
		if err != nil || v.Control != "MSG-01" || v.Flag != "H" || v.Value != "12.5" {
			t.Fatal(v, err)
		}
	}
	for before, after := range map[string]string{"Ivy": "Ives", "SYN-001": "SYN-000", "19840516": "19850516", "R01": "R02", "|T|": "|P|", "|NM|": "|TX|", "|||F": "|||P", "mg/dL": "", "|H|": "|ZZ|", "12.5": "120..0", "10-12": "13-12", "Example marker": "<img>", "OBR": "NTE", "ORDER-01": "ORDER^2", "2.5.1": "2.4", "140500": "100000", "EX01": "EX01~EX02", "|MSG-01": "|MSG-01\rACK"} {
		if _, err := parse(strings.Replace(msg, before, after, 1)); err == nil {
			t.Fatal(before)
		}
	}
	if LabACK("bad|id", "AA", "ack1", time.Now()) != "" {
		t.Fatal("bad correlation")
	}
}
