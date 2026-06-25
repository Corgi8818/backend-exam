package main

import (
	"testing"
	"time"
)

type node struct {
	Name string
	Age  int
	Next *node
}

// 基本：指標指向 struct，string 欄位頭尾空白被移除
func TestTrimPointerStructField(t *testing.T) {
	n := &node{Name: "  hello  ", Age: 1}

	TrimAllStrings(n)

	if n.Name != "hello" {
		t.Fatalf("want %q, got %q", "hello", n.Name)
	}
}

// 巢狀指標鏈：每一層的 Name 都要被 trim
func TestTrimNestedPointerChain(t *testing.T) {
	n := &node{
		Name: " a ",
		Next: &node{
			Name: " b ",
			Next: &node{Name: " c "},
		},
	}

	TrimAllStrings(n)

	if n.Name != "a" || n.Next.Name != "b" || n.Next.Next.Name != "c" {
		t.Fatalf("chain not trimmed: %q/%q/%q", n.Name, n.Next.Name, n.Next.Next.Name)
	}
}

// 雙重指標：對應 main 中 TrimAllStrings(&a)，a 本身已是 *node
func TestTrimDoublePointer(t *testing.T) {
	a := &node{Name: " name ", Next: &node{Name: " name2 "}}

	TrimAllStrings(&a)

	if a.Name != "name" || a.Next.Name != "name2" {
		t.Fatalf("double pointer not trimmed: %q/%q", a.Name, a.Next.Name)
	}
}

// 循環引用：a.Next = a 不可造成無限遞迴，且 Name 仍被正確 trim
func TestTrimCyclicReference(t *testing.T) {
	a := &node{Name: " name "}
	a.Next = a // 自我循環

	done := make(chan struct{})
	go func() {
		TrimAllStrings(&a)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("TrimAllStrings 在循環引用下沒有結束（疑似無限遞迴）")
	}

	if a.Name != "name" {
		t.Fatalf("want %q, got %q", "name", a.Name)
	}
	if a.Next.Next.Name != "name" {
		t.Fatalf("循環後取值錯誤: %q", a.Next.Next.Name)
	}
}

// slice 內的字串元素要被 trim
func TestTrimSliceOfStrings(t *testing.T) {
	s := []string{" x ", " y ", "z "}

	TrimAllStrings(&s)

	if s[0] != "x" || s[1] != "y" || s[2] != "z" {
		t.Fatalf("slice not trimmed: %#v", s)
	}
}

// slice 內 struct 的字串欄位要被 trim
func TestTrimSliceOfStructs(t *testing.T) {
	s := []node{{Name: " a "}, {Name: " b "}}

	TrimAllStrings(s)

	if s[0].Name != "a" || s[1].Name != "b" {
		t.Fatalf("slice of structs not trimmed: %#v", s)
	}
}

// map 的字串 value 要被 trim
func TestTrimMapStringValues(t *testing.T) {
	m := map[string]string{"k1": " v1 ", "k2": "v2 "}

	TrimAllStrings(m)

	if m["k1"] != "v1" || m["k2"] != "v2" {
		t.Fatalf("map values not trimmed: %#v", m)
	}
}

// nil 指標不可 panic
func TestTrimNilPointerSafe(t *testing.T) {
	var n *node

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("nil 指標造成 panic: %v", r)
		}
	}()

	TrimAllStrings(n)
	TrimAllStrings(&n)
}

// 非字串欄位不受影響
func TestTrimNonStringUntouched(t *testing.T) {
	n := &node{Name: " a ", Age: 42}

	TrimAllStrings(n)

	if n.Age != 42 {
		t.Fatalf("Age 不應被更動: %d", n.Age)
	}
}

// interface（any）包字串：透過可定址容器傳入時應被 trim
func TestTrimInterfaceWrappedString(t *testing.T) {
	box := struct{ Val any }{Val: " hello "}

	TrimAllStrings(&box)

	if box.Val != "hello" {
		t.Fatalf("interface 包字串未 trim: %q", box.Val)
	}
}

// interface（any）包值型別 struct：內部字串欄位應被 trim
func TestTrimInterfaceWrappedStruct(t *testing.T) {
	type inner struct{ Name string }
	box := struct{ Val any }{Val: inner{Name: " world "}}

	TrimAllStrings(&box)

	if got := box.Val.(inner).Name; got != "world" {
		t.Fatalf("interface 包 struct 內字串未 trim: %q", got)
	}
}

// []any 內的字串元素應被 trim
func TestTrimSliceOfAny(t *testing.T) {
	s := []any{" x ", " y "}

	TrimAllStrings(&s)

	if s[0] != "x" || s[1] != "y" {
		t.Fatalf("[]any 未 trim: %#v", s)
	}
}

// map[string]any 的字串 value 應被 trim
func TestTrimMapStringAny(t *testing.T) {
	m := map[string]any{"a": " z "}

	TrimAllStrings(m)

	if m["a"] != "z" {
		t.Fatalf("map[string]any 未 trim: %#v", m)
	}
}
