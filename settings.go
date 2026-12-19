package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Both the editor and the XML writer use the same display ranges.
// Only ratio fields are stored as fractions.
//
//go:embed web/serverFields.json
var fieldJSON []byte

type fieldSpec struct {
	Title, Type string
	Range       *struct {
		Min float64
		Max *float64
	}
}

var fieldSpecs = func() map[string]fieldSpec {
	var specs map[string]fieldSpec
	if err := json.Unmarshal(fieldJSON, &specs); err != nil {
		panic(err)
	}
	out := map[string]fieldSpec{}
	for k, v := range specs {
		out[strings.ToLower(k)] = v
	}
	return out
}()

func validateNumber(field, s string) error {
	f := fieldSpecs[strings.ToLower(field)]
	if f.Range == nil {
		return nil
	}
	v, e := strconv.ParseFloat(s, 32)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || strings.ContainsAny(s, "xX_") {
		return fmt.Errorf("%s 需要有效数字", f.Title)
	}
	if f.Type == "number" {
		n, e := strconv.Atoi(s)
		if e != nil {
			return fmt.Errorf("%s 需要整数", f.Title)
		}
		v = float64(n)
	} else {
		v, _ = strconv.ParseFloat(s, 64)
	}
	if f.Type == "percentage" {
		v *= 100
	}
	if v < f.Range.Min {
		return fmt.Errorf("%s 不能小于 %g", f.Title, f.Range.Min)
	}
	if f.Range.Max != nil && v > *f.Range.Max {
		return fmt.Errorf("%s 不能大于 %g", f.Title, *f.Range.Max)
	}
	return nil
}
