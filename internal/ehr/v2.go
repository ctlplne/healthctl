package ehr

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This adapter accepts the documented, test-mode single-result interface only.
// No socket, outbound ACK, patient creation or free-text notes.
type LabResult struct {
	Control   string    `json:"control"`
	Order     string    `json:"order"`
	Code      string    `json:"code"`
	Label     string    `json:"label"`
	Unit      string    `json:"unit"`
	Value     string    `json:"value"`
	Range     string    `json:"range"`
	Flag      string    `json:"flag"`
	Status    string    `json:"status"`
	Collected time.Time `json:"collected"`
	Sent      time.Time `json:"sent"`
}

var (
	labID          = regexp.MustCompile(`^[A-Za-z0-9.-]{1,20}$`)
	labName        = regexp.MustCompile(`^[A-Za-z][A-Za-z .'-]{0,39}$`)
	labCode        = regexp.MustCompile(`^[A-Za-z0-9.-]{1,20}\^[A-Za-z][A-Za-z0-9 ()-]{0,47}\^L$`)
	labValue       = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,7})(\.[0-9]{1,6})?$`)
	labRange       = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?-[0-9]+(\.[0-9]+)?)?$`)
	ErrLabFormat   = errors.New("Unsupported test message. Check the local ORU profile and send one numeric final or corrected result.")
	ErrLabIdentity = errors.New("The record could not be matched. Check the record number, name and birth year at the source.")
)

func ParseORU(raw, number, name string, year int) (LabResult, error) {
	var r LabResult
	if len(raw) > 8192 {
		return r, ErrLabFormat
	}
	rows := strings.Split(strings.TrimSuffix(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(raw), "\n"), "\n")
	if len(rows) != 4 {
		return r, ErrLabFormat
	}
	h, p, o, x := strings.Split(rows[0], "|"), strings.Split(rows[1], "|"), strings.Split(rows[2], "|"), strings.Split(rows[3], "|")
	if len(h) != 12 || h[0] != "MSH" || h[1] != `^~\&` || h[2] != "LAB" || h[3] != "SYNTH" || h[4] != "HEALTHCTL" || h[5] != "LOCAL" || h[7] != "" || h[8] != "ORU^R01^ORU_R01" || !labID.MatchString(h[9]) || h[10] != "T" || h[11] != "2.5.1" {
		return r, ErrLabFormat
	}
	r.Control = h[9]
	if len(p) != 8 || p[0] != "PID" || p[1] != "1" || p[2] != "" || p[4] != "" || p[6] != "" {
		return r, ErrLabFormat
	}
	family, given, ok := strings.Cut(p[5], "^")
	dob, err := time.Parse("20060102", p[7])
	if !ok || !labName.MatchString(family) || !labName.MatchString(given) || !labID.MatchString(number) || p[3] != number+"^^^LOCAL^MR" || !strings.EqualFold(given+" "+family, name) || err != nil || dob.Year() != year || year < 1900 {
		return r, ErrLabIdentity
	}
	if len(o) != 8 || o[0] != "OBR" || o[1] != "1" || o[2] != "" || !labID.MatchString(o[3]) || o[4] != "PANEL^Test panel^L" || o[5] != "" || o[6] != "" {
		return r, ErrLabFormat
	}
	if len(x) != 12 || x[0] != "OBX" || x[1] != "1" || x[2] != "NM" || !labCode.MatchString(x[3]) || x[4] != "" || !labValue.MatchString(x[5]) || !slices.Contains([]string{"mg/dL", "mmol/L", "g/dL", "10*9/L", "%"}, x[6]) || len(x[7]) > 32 || !labRange.MatchString(x[7]) || !slices.Contains([]string{"", "N", "H", "L", "HH", "LL"}, x[8]) || x[9] != "" || x[10] != "" || (x[11] != "F" && x[11] != "C") {
		return r, ErrLabFormat
	}
	const ts = "20060102150405-0700"
	collected, err := time.Parse(ts, o[7])
	if err != nil || collected.Format(ts) != o[7] || collected.Before(dob.Add(-24*time.Hour)) {
		return r, ErrLabFormat
	}
	sent, err := time.Parse(ts, h[6])
	if err != nil || sent.Format(ts) != h[6] || sent.Before(collected) || sent.After(time.Now().Add(2*time.Minute)) {
		return r, ErrLabFormat
	}
	if a, b, ok := strings.Cut(x[7], "-"); ok {
		lo, _ := strconv.ParseFloat(a, 64)
		hi, _ := strconv.ParseFloat(b, 64)
		if !labValue.MatchString(a) || !labValue.MatchString(b) || lo > hi {
			return r, ErrLabFormat
		}
	}
	code := strings.Split(x[3], "^")
	return LabResult{Control: h[9], Order: o[3], Code: code[0], Label: code[1], Value: x[5], Unit: x[6], Range: x[7], Flag: x[8], Status: x[11], Collected: collected.UTC(), Sent: sent.UTC()}, nil
}

// Only a valid incoming MSH receives a correlated local acknowledgment.
func LabACK(control, status, id string, now time.Time) string {
	if !labID.MatchString(control) || !labID.MatchString(id) || !slices.Contains([]string{"AA", "AE", "AR"}, status) {
		return ""
	}
	return fmt.Sprintf("MSH|^~\\&|HEALTHCTL|LOCAL|LAB|SYNTH|%s||ACK^R01^ACK|%s|T|2.5.1\rMSA|%s|%s\r", now.UTC().Format("20060102150405-0700"), id, status, control)
}
