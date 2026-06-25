package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// TrimAllStrings 遞迴走訪 a 指向的資料結構，移除所有可設定字串欄位的頭尾空白。
// 支援指標、interface、struct、slice、array、map，並以指標位址偵測循環引用避免無限遞迴。
// 未匯出欄位因 reflect 無法寫入而安全略過。
func TrimAllStrings(a any) {
	trimValue(reflect.ValueOf(a), map[visited]bool{})
}

// visited 以「型別 + 指標位址」唯一識別已走訪的指標/slice/map，用於偵測循環引用。
type visited struct {
	typ reflect.Type
	ptr uintptr
}

func trimValue(v reflect.Value, seen map[visited]bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		key := visited{v.Type(), v.Pointer()}
		if seen[key] {
			return
		}
		seen[key] = true
		trimValue(v.Elem(), seen)

	case reflect.Interface:
		if v.IsNil() {
			return
		}
		// interface 內含指標可直接遞迴；內含值型別時 v.Elem() 為不可定址副本，
		// 需複製成可定址值處理後再寫回 interface。
		elem := v.Elem()
		if elem.Kind() == reflect.Pointer {
			trimValue(elem, seen)
			return
		}
		if v.CanSet() {
			nv := reflect.New(elem.Type()).Elem()
			nv.Set(elem)
			trimValue(nv, seen)
			v.Set(nv)
		}

	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			trimValue(v.Field(i), seen)
		}

	case reflect.Slice:
		if v.IsNil() {
			return
		}
		key := visited{v.Type(), v.Pointer()}
		if seen[key] {
			return
		}
		seen[key] = true
		for i := 0; i < v.Len(); i++ {
			trimValue(v.Index(i), seen)
		}

	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			trimValue(v.Index(i), seen)
		}

	case reflect.Map:
		if v.IsNil() {
			return
		}
		key := visited{v.Type(), v.Pointer()}
		if seen[key] {
			return
		}
		seen[key] = true
		trimMap(v, seen)

	case reflect.String:
		if v.CanSet() {
			v.SetString(strings.TrimSpace(v.String()))
		}
	}
}

// trimMap 處理 map：map 元素不可定址，需取出副本處理後再寫回。
func trimMap(v reflect.Value, seen map[visited]bool) {
	for _, mk := range v.MapKeys() {
		mv := v.MapIndex(mk)
		nv := reflect.New(mv.Type()).Elem()
		nv.Set(mv)
		trimValue(nv, seen)
		v.SetMapIndex(mk, nv)
	}
}

func main() {
	type Person struct {
		Name string
		Age  int
		Next *Person
	}

	a := &Person{
		Name: " name ",
		Age:  20,
		Next: &Person{
			Name: " name2 ",
			Age:  21,
			Next: &Person{
				Name: " name3 ",
				Age:  22,
			},
		},
	}

	TrimAllStrings(&a)
	m, _ := json.Marshal(a)
	fmt.Println(string(m))

	a.Next = a // 製造循環引用
	TrimAllStrings(&a)
	fmt.Println(a.Next.Next.Name == "name")
}
