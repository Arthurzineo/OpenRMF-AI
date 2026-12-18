package organizational_profile

import (
	"fmt"
	"strings"
	"testing"
)

func TestDefaultProfileItemsCounts(t *testing.T) {
	counts := map[Function]int{}
	codes := map[string]bool{}

	for _, item := range DefaultProfileItems {
		counts[item.Function]++
		if codes[item.Code] {
			t.Fatalf("duplicate default profile item code %q", item.Code)
		}
		codes[item.Code] = true
		if item.Code == "" || item.Category == "" || item.Title == "" {
			t.Fatalf("default profile item has empty required field: %#v", item)
		}
	}

	want := map[Function]int{
		FunctionGovern:  19,
		FunctionMap:     18,
		FunctionMeasure: 22,
		FunctionManage:  13,
	}
	for function, count := range want {
		if counts[function] != count {
			t.Fatalf("DefaultProfileItems count for %s = %d, want %d", function, counts[function], count)
		}
	}
	if len(DefaultProfileItems) != 72 {
		t.Fatalf("DefaultProfileItems length = %d, want 72", len(DefaultProfileItems))
	}
}

// The count alone would miss a replaced NIST code. Keep the exact Core code
// inventory stable; this does not assert that each outcome has a workflow.
func TestDefaultProfileItemsMatchNISTCoreCodes(t *testing.T) {
	sections := map[Function]map[int]int{
		FunctionGovern:  {1: 7, 2: 3, 3: 2, 4: 3, 5: 2, 6: 2},
		FunctionMap:     {1: 6, 2: 3, 3: 5, 4: 2, 5: 2},
		FunctionMeasure: {1: 3, 2: 13, 3: 3, 4: 3},
		FunctionManage:  {1: 4, 2: 4, 3: 2, 4: 3},
	}

	expected := make(map[string]Function, 72)
	for function, groups := range sections {
		for section, maxSubcategory := range groups {
			for subcategory := 1; subcategory <= maxSubcategory; subcategory++ {
				code := fmt.Sprintf("%s %d.%d", strings.ToUpper(string(function)), section, subcategory)
				expected[code] = function
			}
		}
	}

	seen := make(map[string]bool, len(DefaultProfileItems))
	for _, item := range DefaultProfileItems {
		function, ok := expected[item.Code]
		if !ok {
			t.Errorf("unexpected NIST Core code %q", item.Code)
			continue
		}
		if item.Function != function {
			t.Errorf("code %q has function %q, want %q", item.Code, item.Function, function)
		}
		seen[item.Code] = true
	}
	for code := range expected {
		if !seen[code] {
			t.Errorf("missing NIST Core code %q", code)
		}
	}
}
