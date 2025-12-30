package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const (
	baseURL    = "http://localhost:3000"
	totalOps   = 100_000
	concurrent = 64

	setRatio = 0.30 // 30% SET, 70% GET
)

// ---------- payload ----------

type SetPayload struct {
	Value string `json:"value"`
	TTL   int    `json:"ttl,omitempty"`
}

// ---------- stats ----------

type LatencyStats struct {
	mu  sync.Mutex
	lat []time.Duration
}

// ---------- main ----------

func main() {
	// Use all CPU cores (important on Windows)
	runtime.GOMAXPROCS(runtime.NumCPU())

	rand.Seed(time.Now().UnixNano())

	// Windows-optimized HTTP transport
	transport := &http.Transport{
		MaxIdleConns:        10000,
		MaxIdleConnsPerHost: 10000,
		MaxConnsPerHost:     10000,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
	}

	fmt.Println("🚀 MIXED KV BENCHMARK (30% SET / 70% GET)")
	fmt.Printf("CPU cores   : %d\n", runtime.NumCPU())
	fmt.Printf("Concurrency : %d\n", concurrent)
	fmt.Printf("Total ops   : %d\n", totalOps)

	// Pre-generate keyspace
	keyspaceSize := totalOps / 2
	keys := make([]string, keyspaceSize)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%d", i)
	}

	latencies := &LatencyStats{
		lat: make([]time.Duration, 0, totalOps),
	}

	var setCount uint64
	var getCount uint64

	start := time.Now()
	runWorkers(client, keys, latencies, &setCount, &getCount)
	elapsed := time.Since(start)

	printReport(latencies.lat, elapsed, setCount, getCount)
}

// ---------- worker pool ----------

func runWorkers(
	client *http.Client,
	keys []string,
	stats *LatencyStats,
	setCount *uint64,
	getCount *uint64,
) {
	jobs := make(chan int, totalOps)
	var wg sync.WaitGroup

	// Workers
	for w := 0; w < concurrent; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				if rand.Float64() < setRatio {
					doSET(client, keys, stats)
					atomic.AddUint64(setCount, 1)
				} else {
					doGET(client, keys, stats)
					atomic.AddUint64(getCount, 1)
				}
			}
		}()
	}

	// Feed jobs
	for i := 0; i < totalOps; i++ {
		jobs <- i
	}
	close(jobs)

	wg.Wait()
}

// ---------- operations ----------

func doSET(client *http.Client, keys []string, stats *LatencyStats) {
	key := keys[rand.Intn(len(keys))]
	value := randomString(32)

	body, _ := json.Marshal(SetPayload{
		Value: value,
		TTL:   60,
	})

	req, _ := http.NewRequest(
		http.MethodPost,
		baseURL+"/set/"+key,
		bytes.NewBuffer(body),
	)
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := client.Do(req)
	lat := time.Since(start)

	if err == nil {
		resp.Body.Close()
		stats.mu.Lock()
		stats.lat = append(stats.lat, lat)
		stats.mu.Unlock()
	}
}

func doGET(client *http.Client, keys []string, stats *LatencyStats) {
	key := keys[rand.Intn(len(keys))]

	start := time.Now()
	resp, err := client.Get(baseURL + "/get/" + key)
	lat := time.Since(start)

	if err == nil {
		resp.Body.Close()
		stats.mu.Lock()
		stats.lat = append(stats.lat, lat)
		stats.mu.Unlock()
	}
}

// ---------- reporting ----------

func printReport(lat []time.Duration, elapsed time.Duration, setCount, getCount uint64) {
	if len(lat) == 0 {
		fmt.Println("❌ No successful requests")
		return
	}

	sort.Slice(lat, func(i, j int) bool {
		return lat[i] < lat[j]
	})

	p50 := percentile(lat, 0.50)
	p95 := percentile(lat, 0.95)
	p99 := percentile(lat, 0.99)

	totalOpsDone := float64(setCount + getCount)

	fmt.Println("\n📊 PERFORMANCE REPORT")
	fmt.Printf("Total time     : %v\n", elapsed)
	fmt.Printf("Total ops      : %d\n", setCount+getCount)
	fmt.Printf("SET ops        : %d (%.0f%%)\n", setCount, 100*float64(setCount)/totalOpsDone)
	fmt.Printf("GET ops        : %d (%.0f%%)\n", getCount, 100*float64(getCount)/totalOpsDone)
	fmt.Printf("Ops/sec        : %.0f\n", totalOpsDone/elapsed.Seconds())

	fmt.Println("\n⏱️ LATENCY")
	fmt.Printf("p50            : %v\n", p50)
	fmt.Printf("p95            : %v\n", p95)
	fmt.Printf("p99            : %v\n", p99)
}

// ---------- utils ----------

func percentile(lat []time.Duration, p float64) time.Duration {
	index := int(float64(len(lat))*p + 0.5)
	if index >= len(lat) {
		index = len(lat) - 1
	}
	return lat[index]
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}
