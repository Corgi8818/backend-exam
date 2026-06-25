package main

import (
	"testing"
	"time"
)

// 物品總數應為 30，三種各 10 件
func TestBuildItems_ThirtyTotalTenEach(t *testing.T) {
	items := buildItems()

	if len(items) != 30 {
		t.Fatalf("want 30 items, got %d", len(items))
	}

	var c1, c2, c3 int
	for _, it := range items {
		switch it.(type) {
		case Item1:
			c1++
		case Item2:
			c2++
		case Item3:
			c3++
		default:
			t.Fatalf("非預期的物品型別 %T", it)
		}
	}
	if c1 != 10 || c2 != 10 || c3 != 10 {
		t.Fatalf("want 10 each, got Item1=%d Item2=%d Item3=%d", c1, c2, c3)
	}
}

// 需求：三種物品處理時間需不一樣
func TestProcessingDurationsDiffer(t *testing.T) {
	d1, d2, d3 := itemDuration(Item1{}), itemDuration(Item2{}), itemDuration(Item3{})
	if d1 == d2 || d2 == d3 || d1 == d3 {
		t.Fatalf("三種物品處理時間必須互不相同: Item1=%v Item2=%v Item3=%v", d1, d2, d3)
	}
	if d1 <= 0 || d2 <= 0 || d3 <= 0 {
		t.Fatalf("處理時間應為正值: %v/%v/%v", d1, d2, d3)
	}
}

// 所有物品都應被某位員工處理，且件數加總等於物品總數
func TestProcess_AllItemsProcessed(t *testing.T) {
	employees := newEmployees(5)
	items := buildItems()
	want := len(items)

	total := process(employees, items)

	sum := 0
	for _, e := range employees {
		sum += e.Processed
	}
	if sum != want {
		t.Fatalf("want %d items processed, got %d", want, sum)
	}
	if total <= 0 {
		t.Fatalf("總處理時間應 > 0, got %v", total)
	}
}

// 5 名員工並行處理，wall-clock 應明顯小於序列處理的時間總和
func TestProcess_RunsConcurrently(t *testing.T) {
	items := buildItems()

	var serial time.Duration
	for _, it := range items {
		serial += itemDuration(it)
	}

	employees := newEmployees(5)
	total := process(employees, items)

	if total >= serial {
		t.Fatalf("並行總時間 %v 應明顯小於序列總時間 %v", total, serial)
	}
}
