// Package jvm genera los argumentos de la máquina virtual.
package jvm

import "fmt"

type Input struct {
	Java               int // versión mayor de Java
	TotalMB            int // RAM física
	RequestedMB, Cores int
	Preset             string // fps | balanced | low
	GC                 string // auto | g1 | zgc
}

type Result struct {
	HeapMB int      `json:"heapMB"`
	GC     string   `json:"gc"`
	Flags  []string `json:"flags"`
}

// Heap elige memoria sin asfixiar al sistema operativo.
func Heap(totalMB int, preset string, requested int) int {
	if totalMB <= 0 {
		totalMB = 8192
	}
	h := requested
	if h == 0 {
		switch {
		case totalMB <= 4608:
			h = 1536
		case totalMB <= 8704:
			h = 3072
		case totalMB <= 16896:
			h = 4096
		default:
			h = 6144
		}
		if preset == "low" && h > 2048 {
			h = 2048
		}
	}
	// Reservar al menos 1.5 GB para Windows y la memoria fuera del heap.
	if limit := totalMB - 1536; h > limit {
		h = limit
	}
	if h < 1024 {
		h = 1024
	}
	return h
}

func Generate(in Input) Result {
	heap := Heap(in.TotalMB, in.Preset, in.RequestedMB)
	gc := in.GC
	// ZGC generacional (Java 21+) da pausas mínimas, pero necesita margen.
	if gc == "auto" || gc == "" {
		gc = "g1"
		if in.Java >= 21 && heap >= 6144 && in.Cores >= 8 && in.Preset != "low" {
			gc = "zgc"
		}
	}
	if gc == "zgc" && in.Java < 17 {
		gc = "g1"
	}
	xms := heap / 2
	if xms > 2048 {
		xms = 2048
	}
	f := []string{fmt.Sprintf("-Xms%dM", xms), fmt.Sprintf("-Xmx%dM", heap), "-XX:+DisableExplicitGC"}
	if gc == "zgc" {
		f = append(f, "-XX:+UseZGC")
		if in.Java >= 21 && in.Java < 23 {
			f = append(f, "-XX:+ZGenerational")
		}
	} else {
		region, pause := 8, 50
		if heap >= 8192 {
			region = 16
		}
		if in.Preset == "fps" {
			pause = 37
		}
		f = append(f, "-XX:+UseG1GC", "-XX:+ParallelRefProcEnabled",
			fmt.Sprintf("-XX:MaxGCPauseMillis=%d", pause),
			"-XX:+UnlockExperimentalVMOptions", "-XX:G1NewSizePercent=30", "-XX:G1MaxNewSizePercent=40",
			fmt.Sprintf("-XX:G1HeapRegionSize=%dM", region), "-XX:G1ReservePercent=20",
			"-XX:InitiatingHeapOccupancyPercent=15")
	}
	if in.Java >= 25 {
		f = append(f, "-XX:+UseCompactObjectHeaders") // menos RAM por objeto
	}
	if in.Preset == "low" && in.Java >= 17 {
		f = append(f, "-XX:+UseStringDeduplication")
	}
	return Result{HeapMB: heap, GC: gc, Flags: f}
}
