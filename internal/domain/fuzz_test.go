// Copyright 2026 ALTESSA SOLUTIONS INC.
// Use of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package domain

import (
	"encoding/json/v2"
	"strconv"
	"strings"
	"testing"
)

// FuzzWireInt64 decodes arbitrary JSON as a WireInt64. A value it accepts must survive a round trip through both of its wire
// spellings, the bare number and the quoted string, unchanged: the type exists so that no snowflake loses a bit on the way.
func FuzzWireInt64(f *testing.F) {
	for _, seed := range []string{
		`0`, `-1`, `42`, `"42"`, `" 42 "`, `9007199254740993`, `"9007199254740993"`,
		`9223372036854775807`, `-9223372036854775808`, `9223372036854775808`, `1.5`, `1e3`, `"x"`, `null`, `true`, `""`, `"1"`,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		var v WireInt64
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return
		}

		text := strconv.FormatInt(int64(v), 10)

		for _, spelling := range []string{text, strconv.Quote(text)} {
			var back WireInt64
			if err := json.Unmarshal([]byte(spelling), &back); err != nil || back != v {
				t.Fatalf("%s decoded to %d, but %s decodes to (%d, %v)", raw, v, spelling, back, err)
			}
		}
	})
}

// FuzzEntryUnmarshal decodes arbitrary JSON through every entry type the listings and account calls return. None may panic, and an
// Entry that decodes keeps its MD5 lowercase.
func FuzzEntryUnmarshal(f *testing.F) {
	for _, seed := range []string{
		`{"id":"9007199254740993","directoryId":2,"fileName":"a","isFolder":"Y","size":"42","md5":"ABC","createTime":"1234567890000"}`,
		`{"id":1,"directoryId":{},"fileName":null,"empty":"N"}`,
		`{"id":"5","name":"n.note","path_display":"/Note/n.note","parent_path":"/Note","tag":"file","size":3,"lastUpdateTime":"1"}`,
		`{"userId":"7","userName":"u","countryCode":86}`,
		`{"used":"12","allocationVO":{"allocated":100}}`,
		`{"used":null}`,
		`{"id":{}}`,
		`[]`,
		`null`,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		data := []byte(raw)

		var e Entry
		if err := json.Unmarshal(data, &e); err == nil && e.MD5 != strings.ToLower(e.MD5) {
			t.Fatalf("%s kept an MD5 with capitals: %q", raw, e.MD5)
		}

		// For the other types only a panic is a failure.
		for _, target := range []any{new(DeviceEntry), new(Folder), new(User), new(SpaceUsage)} {
			_ = json.Unmarshal(data, target)
		}
	})
}
