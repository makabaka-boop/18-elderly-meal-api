package service_test

import (
	"testing"

	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/service"
)

func TestConflictNames(t *testing.T) {
	seafood := model.Tag{ID: 1, Name: "seafood"}
	peanut := model.Tag{ID: 2, Name: "peanut"}
	vegan := model.Tag{ID: 3, Name: "vegan"}

	cases := []struct {
		name    string
		elder   []model.Tag
		dishes  []model.Dish
		wantCnt int
		wantAny string
	}{
		{
			name:    "no conflict",
			elder:   []model.Tag{vegan},
			dishes:  []model.Dish{{ID: 1, Name: "豆腐", AllergyTags: []int64{1, 2}}},
			wantCnt: 0,
		},
		{
			name:    "single conflict",
			elder:   []model.Tag{seafood},
			dishes:  []model.Dish{{ID: 1, Name: "红烧鱼", AllergyTags: []int64{1}}},
			wantCnt: 1,
			wantAny: "seafood",
		},
		{
			name:  "multiple conflicts across dishes",
			elder: []model.Tag{seafood, peanut},
			dishes: []model.Dish{
				{Name: "红烧鱼", AllergyTags: []int64{1}},
				{Name: "花生米", AllergyTags: []int64{2}},
				{Name: "青菜", AllergyTags: []int64{}},
			},
			wantCnt: 2,
			wantAny: "seafood",
		},
		{
			name:  "same tag in multiple dishes reported once",
			elder: []model.Tag{seafood},
			dishes: []model.Dish{
				{Name: "红烧鱼", AllergyTags: []int64{1}},
				{Name: "虾仁", AllergyTags: []int64{1}},
			},
			wantCnt: 1,
		},
		{
			name:    "elder with no tags",
			elder:   nil,
			dishes:  []model.Dish{{Name: "红烧鱼", AllergyTags: []int64{1}}},
			wantCnt: 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := service.ConflictNames(c.elder, c.dishes)
			if len(got) != c.wantCnt {
				t.Fatalf("got %v, want %d conflicts", got, c.wantCnt)
			}
			if c.wantAny != "" {
				found := false
				for _, g := range got {
					if contains(g, c.wantAny) {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected a conflict containing %q, got %v", c.wantAny, got)
				}
			}
		})
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
