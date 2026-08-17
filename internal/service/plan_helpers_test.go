package service_test

import (
	"testing"

	"elderly-meal-api/internal/model"
)

// TestWeekdayHelpers covers ISO weekday parsing, matching and validation without
// needing a database.
func TestWeekdayHelpers(t *testing.T) {
	// 2026-08-17 is a Monday (ISO weekday 1).
	cases := []struct {
		date string
		iso  int
	}{
		{"2026-08-17", 1}, // Monday
		{"2026-08-18", 2}, // Tuesday
		{"2026-08-21", 5}, // Friday
		{"2026-08-23", 7}, // Sunday
	}
	for _, c := range cases {
		iso, err := model.ISOWeekday(c.date)
		if err != nil {
			t.Fatalf("ISOWeekday(%s): %v", c.date, err)
		}
		if iso != c.iso {
			t.Fatalf("ISOWeekday(%s)=%d, want %d", c.date, iso, c.iso)
		}
	}

	// weekday matching
	if ok, _ := model.WeekdayMatches("2026-08-17", []int{1, 3, 5}); !ok {
		t.Fatal("Monday should match [1,3,5]")
	}
	if ok, _ := model.WeekdayMatches("2026-08-18", []int{1, 3, 5}); ok {
		t.Fatal("Tuesday should not match [1,3,5]")
	}
	if ok, _ := model.WeekdayMatches("2026-08-23", []int{7}); !ok {
		t.Fatal("Sunday should match [7]")
	}
	// bad date
	if _, err := model.WeekdayMatches("not-a-date", []int{1}); err == nil {
		t.Fatal("expected error for bad date")
	}

	// join / parse round trip
	round := model.ParseWeekdays(model.JoinWeekdays([]int{1, 3, 5, 7}))
	if len(round) != 4 || round[0] != 1 || round[3] != 7 {
		t.Fatalf("weekday round trip failed: %v", round)
	}
	if model.JoinWeekdays(nil) != "" {
		t.Fatal("empty weekdays should join to empty string")
	}
	// parse tolerates junk
	if got := model.ParseWeekdays("1,xx,3,9,5"); len(got) != 3 || got[2] != 5 {
		t.Fatalf("parse weekdays got %v", got)
	}
}

// TestValidateWeekdays checks the weekday-set validation rules.
func TestValidateWeekdays(t *testing.T) {
	if err := model.ValidateWeekdays(nil); err == nil {
		t.Fatal("empty weekdays should be rejected")
	}
	if err := model.ValidateWeekdays([]int{}); err == nil {
		t.Fatal("empty weekdays slice should be rejected")
	}
	if err := model.ValidateWeekdays([]int{0}); err == nil {
		t.Fatal("weekday 0 should be rejected")
	}
	if err := model.ValidateWeekdays([]int{8}); err == nil {
		t.Fatal("weekday 8 should be rejected")
	}
	if err := model.ValidateWeekdays([]int{1, 1}); err == nil {
		t.Fatal("duplicate weekday should be rejected")
	}
	if err := model.ValidateWeekdays([]int{1, 3, 5}); err != nil {
		t.Fatalf("valid weekdays rejected: %v", err)
	}
}
