package main

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// 員工數量與每種物品的數量
const (
	employeeCount = 5
	itemsPerKind  = 10
)

// 三種物品各自的處理耗時，需互不相同（模擬不同的耗時操作）
const (
	item1Duration = 50 * time.Millisecond
	item2Duration = 100 * time.Millisecond
	item3Duration = 150 * time.Millisecond
)

// Employee 流水線上的員工，記錄自己處理過的物品數量。
type Employee struct {
	ID        int
	Processed int
}

type Item1 struct{}

type Item2 struct{}

type Item3 struct{}

// Item 物品介面，物品透過此介面在流水線上傳遞。
type Item interface {
	// Process 這是一個耗時操作
	Process()
}

func (Item1) Process() { time.Sleep(item1Duration) }

func (Item2) Process() { time.Sleep(item2Duration) }

func (Item3) Process() { time.Sleep(item3Duration) }

// itemDuration 回傳物品的處理耗時，供統計與測試使用。
func itemDuration(it Item) time.Duration {
	switch it.(type) {
	case Item1:
		return item1Duration
	case Item2:
		return item2Duration
	case Item3:
		return item3Duration
	default:
		return 0
	}
}

// itemName 回傳物品的中文名稱，供打印紀錄使用。
func itemName(it Item) string {
	switch it.(type) {
	case Item1:
		return "物品一"
	case Item2:
		return "物品二"
	case Item3:
		return "物品三"
	default:
		return fmt.Sprintf("%T", it)
	}
}

// newEmployees 建立 n 名員工，ID 由 1 起算。
func newEmployees(n int) []*Employee {
	employees := make([]*Employee, n)
	for i := range employees {
		employees[i] = &Employee{ID: i + 1}
	}
	return employees
}

// buildItems 建立三種物品各 itemsPerKind 件，共同以 Item 介面傳遞。
func buildItems() []Item {
	items := make([]Item, 0, 3*itemsPerKind)
	for i := 0; i < itemsPerKind; i++ {
		items = append(items, Item1{}, Item2{}, Item3{})
	}
	return items
}

// work 員工不斷從流水線取出物品處理；一次只處理一件（一種）物品，
// 處理前後各打印一筆紀錄，並累計自己的處理數量。
func (e *Employee) work(jobs <-chan Item, wg *sync.WaitGroup) {
	defer wg.Done()
	for item := range jobs {
		name := itemName(item)
		fmt.Printf("[員工 %d] 開始處理 %s\n", e.ID, name)
		start := time.Now()
		item.Process()
		fmt.Printf("[員工 %d] 完成處理 %s（耗時 %v）\n", e.ID, name, time.Since(start))
		e.Processed++
	}
}

// process 啟動所有員工並行處理流水線上的物品，回傳整體 wall-clock 總耗時。
// 物品透過 channel（Item 介面）派發，每名員工一次只取一件處理。
func process(employees []*Employee, items []Item) time.Duration {
	jobs := make(chan Item, len(items))
	for _, it := range items {
		jobs <- it
	}
	close(jobs)

	var wg sync.WaitGroup
	start := time.Now()
	for _, e := range employees {
		wg.Add(1)
		go e.work(jobs, &wg)
	}
	wg.Wait()
	return time.Since(start)
}

func main() {
	employees := newEmployees(employeeCount)
	items := buildItems()

	// 將物品的處理順序隨機打亂（Go 1.20+ 全域亂數已自動 seed）
	rand.Shuffle(len(items), func(i, j int) {
		items[i], items[j] = items[j], items[i]
	})

	fmt.Printf("==== 流水線開始：%d 名員工，%d 件物品 ====\n", len(employees), len(items))
	total := process(employees, items)

	fmt.Println("==== 統計 ====")
	fmt.Printf("總處理時間：%v\n", total)
	sum := 0
	for _, e := range employees {
		fmt.Printf("員工 %d 共處理 %d 件\n", e.ID, e.Processed)
		sum += e.Processed
	}
	fmt.Printf("總處理件數：%d\n", sum)
}


/*請模擬流水線, 五個員工處理三種物品

1.三種物品數量個十件
2.三種物品處理時間需不一樣
3.物品的處理順序請隨機打亂
4.物品處理需透過 interface 來傳遞
5.每個員工一次只能處理一種物品
6.開始以及結束處理都需要打印紀錄
7.統計總處理時間, 及每個員工處理了多少物品
*/