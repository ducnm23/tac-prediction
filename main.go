package main

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"time"
)

type Record struct {
	UEID      string
	Timestamp time.Time
	TAC       int
}

var (
	ueFreqs = make(map[string]map[int]int)

	ueTrans = make(map[string]map[int]map[int]int)

	globalTrans = make(map[int]map[int]int)

	globalFreqs = make(map[int]int)

	ueTop = make(map[string][]int)

	ueNextTop = make(map[string]map[int][]int)

	globalNext = make(map[int][]int)

	globalTop []int
)

func sortCounts(counts map[int]int) []int {
	type kv struct{ k, v int }
	var list []kv
	for k, v := range counts {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v == list[j].v {
			return list[i].k < list[j].k
		}
		return list[i].v > list[j].v
	})

	keys := make([]int, len(list))
	for i, kv := range list {
		keys[i] = kv.k
	}
	return keys
}

func simulateData(filePath string) error {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	var records [][]string
	records = append(records, []string{"ue_id", "timestamp", "tac", "dwell_time"})

	startDays := 30
	startTime := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	for ue := 1; ue <= 100; ue++ {
		ueID := fmt.Sprintf("UE-%03d", ue)
		home := 10001 + r.Intn(20)
		work := 10001 + r.Intn(20)
		for work == home {
			work = 10001 + r.Intn(20)
		}

		currTime := startTime
		for currTime.Before(startTime.AddDate(0, 0, startDays)) {
			hour := currTime.Hour()
			weekday := currTime.Weekday()
			isWeekend := weekday == time.Saturday || weekday == time.Sunday
			var nextTAC int
			if !isWeekend && hour >= 9 && hour < 17 {
				if r.Float64() < 0.85 {
					nextTAC = work
				} else {
					nextTAC = 10001 + r.Intn(20)
				}
			} else {
				if r.Float64() < 0.90 {
					nextTAC = home
				} else {
					nextTAC = 10001 + r.Intn(20)
				}
			}

			dwell := 60 + r.Intn(180)

			records = append(records, []string{
				ueID,
				currTime.Format(time.RFC3339),
				strconv.Itoa(nextTAC),
				strconv.Itoa(dwell),
			})
			currTime = currTime.Add(time.Duration(dwell) * time.Minute)
		}
	}

	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := csv.NewWriter(file)
	defer writer.Flush()
	return writer.WriteAll(records)
}

func main() {
	csvPath := "simulation_data.csv"
	if _, err := os.Stat(csvPath); os.IsNotExist(err) {
		fmt.Println("Không tìm thấy simulation_data.csv. Đang tự động giả lập dữ liệu di chuyển")
		if err := simulateData(csvPath); err != nil {
			fmt.Printf("Lỗi sinh dữ liệu: %v\n", err)
			return
		}
		fmt.Println("Sinh dữ liệu thành công")
	}

	file, err := os.Open(csvPath)
	if err != nil {
		fmt.Printf("Không tìm thấy file %s. Vui lòng kiểm tra lại\n", csvPath)
		return
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		fmt.Printf("Lỗi đọc file CSV: %v\n", err)
		return
	}

	var parsed []Record
	for idx, row := range records {
		if idx == 0 || len(row) < 3 {
			continue
		}
		t, _ := time.Parse(time.RFC3339, row[1])
		tac, _ := strconv.Atoi(row[2])
		parsed = append(parsed, Record{UEID: row[0], Timestamp: t, TAC: tac})
	}

	sort.Slice(parsed, func(i, j int) bool { return parsed[i].Timestamp.Before(parsed[j].Timestamp) })

	cutoff := parsed[0].Timestamp.AddDate(0, 0, 24)
	var train []Record
	testMap := make(map[string][]Record)
	for _, r := range parsed {
		if r.Timestamp.Before(cutoff) {
			train = append(train, r)
		}
		testMap[r.UEID] = append(testMap[r.UEID], r)
	}

	for _, r := range train {
		if ueFreqs[r.UEID] == nil {
			ueFreqs[r.UEID] = make(map[int]int)
		}
		ueFreqs[r.UEID][r.TAC]++
		globalFreqs[r.TAC]++
	}

	ueRecs := make(map[string][]Record)
	for _, r := range train {
		ueRecs[r.UEID] = append(ueRecs[r.UEID], r)
	}
	for ueID, recs := range ueRecs {
		sort.Slice(recs, func(i, j int) bool { return recs[i].Timestamp.Before(recs[j].Timestamp) })
		if ueTrans[ueID] == nil {
			ueTrans[ueID] = make(map[int]map[int]int)
		}
		for i := 0; i < len(recs)-1; i++ {
			curr, next := recs[i].TAC, recs[i+1].TAC
			if ueTrans[ueID][curr] == nil {
				ueTrans[ueID][curr] = make(map[int]int)
			}
			ueTrans[ueID][curr][next]++
			if globalTrans[curr] == nil {
				globalTrans[curr] = make(map[int]int)
			}
			globalTrans[curr][next]++
		}
	}

	for ueID, counts := range ueFreqs {
		ueTop[ueID] = sortCounts(counts)
	}
	globalTop = sortCounts(globalFreqs)

	for ueID, m := range ueTrans {
		ueNextTop[ueID] = make(map[int][]int)
		for curr, counts := range m {
			ueNextTop[ueID][curr] = sortCounts(counts)
		}
	}
	for curr, counts := range globalTrans {
		globalNext[curr] = sortCounts(counts)
	}

	algos := []struct {
		name string
		pred func(string, int) (int, []int)
	}{
		{"Last Seen", func(_ string, curr int) (int, []int) {
			return curr, []int{curr}
		}},

		{"Most Frequent", func(ueID string, curr int) (int, []int) {
			list := ueTop[ueID]
			if len(list) == 0 {
				return curr, []int{curr}
			}
			return list[0], list
		}},

		{"Markov Bậc 1", func(ueID string, curr int) (int, []int) {
			if list, ok := ueNextTop[ueID][curr]; ok && len(list) > 0 {
				return list[0], list
			}
			if list, ok := globalNext[curr]; ok && len(list) > 0 {
				return list[0], list
			}
			if list, ok := ueTop[ueID]; ok && len(list) > 0 {
				return list[0], list
			}
			return globalTop[0], globalTop
		}},
	}

	fmt.Println("=========================================================================")
	fmt.Println("                 KẾT QUẢ ĐÁNH GIÁ CÁC PHƯƠNG PHÁP DỰ ĐOÁN                ")
	fmt.Println("=========================================================================")
	fmt.Printf(" STT | %-22s | %-12s | %-12s \n", "Phương pháp", "Top-1 Acc", "Top-3 Acc")
	fmt.Println("-----+------------------------+--------------+--------------")

	for idx, algo := range algos {
		total, top1Correct, top3Correct := 0, 0, 0

		for ueID, recs := range testMap {
			sort.Slice(recs, func(i, j int) bool { return recs[i].Timestamp.Before(recs[j].Timestamp) })

			testStartIdx := -1
			for i, rec := range recs {
				if !rec.Timestamp.Before(cutoff) {
					testStartIdx = i
					break
				}
			}
			if testStartIdx <= 0 {
				continue
			}

			for j := testStartIdx; j < len(recs); j++ {
				currTAC := recs[j-1].TAC
				targetTAC := recs[j].TAC

				top1, list := algo.pred(ueID, currTAC)
				total++

				if top1 == targetTAC {
					top1Correct++
				}

				for i := 0; i < len(list) && i < 3; i++ {
					if list[i] == targetTAC {
						top3Correct++
						break
					}
				}
			}
		}

		top1Acc := float64(top1Correct) / float64(total) * 100
		top3Acc := float64(top3Correct) / float64(total) * 100
		fmt.Printf("  %d  | %-22s | %10.2f%% | %10.2f%% \n", idx+1, algo.name, top1Acc, top3Acc)
	}
	fmt.Println("=========================================================================")
}
