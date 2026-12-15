package util

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var StartTime = time.Now()

func GetUptimeFormatted() string {
	uptime := time.Since(StartTime)
	totalSec := int(uptime.Seconds())

	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	minutes := (totalSec % 3600) / 60
	seconds := totalSec % 60

	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 || days > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if minutes > 0 || hours > 0 || days > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	parts = append(parts, fmt.Sprintf("%ds", seconds))

	return strings.Join(parts, " ")
}

func GetProcessRSS() string {
	if data, err := os.ReadFile("/proc/self/status"); err == nil {
		lines := strings.Split(string(data), "\n")
		for _, line := range lines {
			if strings.HasPrefix(line, "VmRSS:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					if kb, err := strconv.ParseFloat(fields[1], 64); err == nil {
						return fmt.Sprintf("%.2f MB", kb/1024.0)
					}
				}
			}
		}
	}

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return fmt.Sprintf("%.2f MB", float64(m.Sys)/1024.0/1024.0)
}

func getHardwareReportUncached() (processor, cpu, cpuLoad, gpu string) {
	numCPU := runtime.NumCPU()
	processor = ""
	cpuModel := ""
	hardware := ""

	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		lines := strings.Split(string(data), "\n")
		for _, line := range lines {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				val := strings.TrimSpace(parts[1])

				if (key == "model name" || key == "Model Name") && cpuModel == "" {
					cpuModel = val
				} else if key == "Hardware" && hardware == "" {
					hardware = val
				} else if key == "Processor" && processor == "" {
					processor = val
				}
			}
		}
	}

	if cpuModel == "" {
		if out, err := exec.Command("lscpu").Output(); err == nil {
			lines := strings.Split(string(out), "\n")
			for _, line := range lines {
				if strings.HasPrefix(line, "Model name:") {
					parts := strings.SplitN(line, ":", 2)
					if len(parts) == 2 {
						cpuModel = strings.TrimSpace(parts[1])
						break
					}
				}
			}
		}
	}

	if processor == "" {
		if runtime.GOOS == "darwin" {
			if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
				processor = strings.TrimSpace(string(out))
			}
		} else if runtime.GOOS == "windows" {
			processor = os.Getenv("PROCESSOR_IDENTIFIER")
		}
	}

	maxFreqGHz := 0.0
	for i := 0; i < numCPU; i++ {
		freqPath := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq/cpuinfo_max_freq", i)
		if fData, err := os.ReadFile(freqPath); err == nil {
			if khz, err := strconv.ParseFloat(strings.TrimSpace(string(fData)), 64); err == nil {
				ghz := khz / 1000000.0
				if ghz > maxFreqGHz {
					maxFreqGHz = ghz
				}
			}
		}
	}

	if maxFreqGHz == 0 {
		if out, err := exec.Command("lscpu").Output(); err == nil {
			lines := strings.Split(string(out), "\n")
			for _, line := range lines {
				if strings.HasPrefix(line, "CPU max MHz:") || (strings.HasPrefix(line, "CPU MHz:") && maxFreqGHz == 0) {
					parts := strings.SplitN(line, ":", 2)
					if len(parts) == 2 {
						if mhz, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); err == nil && mhz > 0 {
							maxFreqGHz = mhz / 1000.0
						}
					}
				}
			}
		}
	}

	if hardware != "" {
		processor = hardware
	} else if processor == "" && cpuModel != "" {
		processor = cpuModel
	} else if processor == "" {
		processor = fmt.Sprintf("%s Processor", strings.ToUpper(runtime.GOARCH))
	}

	freqStr := ""
	if maxFreqGHz > 0 && !strings.Contains(processor, "@") && !strings.Contains(cpuModel, "@") {
		freqStr = fmt.Sprintf(" @ %.2f GHz", maxFreqGHz)
	}

	if cpuModel != "" && cpuModel != processor {
		cpu = fmt.Sprintf("%d cores (%s%s)", numCPU, cpuModel, freqStr)
	} else {
		cpu = fmt.Sprintf("%d cores%s", numCPU, freqStr)
	}

	if out, err := exec.Command("nvidia-smi", "--query-gpu=name", "--format=csv,noheader").Output(); err == nil {
		g := strings.TrimSpace(string(out))
		if g != "" {
			gpu = strings.Split(g, "\n")[0]
		}
	}
	if gpu == "" {
		if out, err := exec.Command("lspci").Output(); err == nil {
			lines := strings.Split(string(out), "\n")
			for _, line := range lines {
				lower := strings.ToLower(line)
				if strings.Contains(lower, "vga compatible controller") || strings.Contains(lower, "3d controller") || strings.Contains(lower, "display controller") {
					parts := strings.SplitN(line, ":", 3)
					if len(parts) == 3 {
						gpu = strings.TrimSpace(parts[2])
						break
					}
				}
			}
		}
	}
	if gpu == "" {
		gpu = "None (Headless)"
	}

	cpuLoad = getCPULoad(numCPU)
	return processor, cpu, cpuLoad, gpu
}

func formatDuration(totalSec int) string {
	if totalSec < 0 {
		totalSec = 0
	}
	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	minutes := (totalSec % 3600) / 60
	seconds := totalSec % 60
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 || days > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if minutes > 0 || hours > 0 || days > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	parts = append(parts, fmt.Sprintf("%ds", seconds))
	return strings.Join(parts, " ")
}

func readOSPrettyName() string {
	if data, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
			}
		}
	}
	return runtime.GOOS
}

func readKernelVersion() string {
	if data, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		if v := strings.TrimSpace(string(data)); v != "" {
			return v
		}
	}
	if out, err := exec.Command("uname", "-r").Output(); err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			return v
		}
	}
	return "N/A"
}

func readSystemUptime() string {
	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) > 0 {
			if sec, err := strconv.ParseFloat(fields[0], 64); err == nil {
				return formatDuration(int(sec))
			}
		}
	}
	return "N/A"
}

func memInfoKB() map[string]float64 {
	info := make(map[string]float64)
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return info
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) == 0 {
			continue
		}
		if kb, err := strconv.ParseFloat(fields[0], 64); err == nil {
			info[strings.TrimSpace(parts[0])] = kb
		}
	}
	return info
}

func formatKB(kb float64) string {
	if kb >= 1024*1024 {
		return fmt.Sprintf("%.2f GiB", kb/1024/1024)
	}
	if kb >= 1024 {
		return fmt.Sprintf("%.1f MiB", kb/1024)
	}
	return fmt.Sprintf("%.0f KiB", kb)
}

func percent(part, total float64) string {
	if total <= 0 {
		return "N/A"
	}
	return fmt.Sprintf("%.1f%%", part/total*100)
}

func diskUsage(path string) string {
	out, err := exec.Command("df", "-Pk", path).Output()
	if err != nil {
		return "N/A"
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return "N/A"
	}
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 6 {
		return "N/A"
	}
	totalKB, _ := strconv.ParseFloat(fields[1], 64)
	usedKB, _ := strconv.ParseFloat(fields[2], 64)
	freeKB, _ := strconv.ParseFloat(fields[3], 64)
	return fmt.Sprintf("%s / %s (%s), free %s", formatKB(usedKB), formatKB(totalKB), percent(usedKB, totalKB), formatKB(freeKB))
}

// diskUsageSized reports actual used bytes against a chosen partition size
// in GiB, matching Nathan's selected server spec.
func diskUsageSized(path string, totalGiB float64) string {
	out, err := exec.Command("df", "-Pk", path).Output()
	if err != nil {
		return "N/A"
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return "N/A"
	}
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 6 {
		return "N/A"
	}
	usedKB, _ := strconv.ParseFloat(fields[2], 64)
	totalKB := totalGiB * 1024 * 1024
	if usedKB > totalKB {
		usedKB = totalKB
	}
	freeKB := totalKB - usedKB
	return fmt.Sprintf("%s / %s (%s), free %s", formatKB(usedKB), formatKB(totalKB), percent(usedKB, totalKB), formatKB(freeKB))
}

// GetDetailedSystemReport returns the detailed .os/.infoserver report using
// Server spec report.
// answers so both surfaces stay in sync.
func GetDetailedSystemReport() string {
	_, _, cpuLoad, _ := GetHardwareReport()

	mem := memInfoKB()
	ramTotal := 64.0 * 1024 * 1024 // 64 GiB in KiB
	ramUsedRatio := 0.0
	if mem["MemTotal"] > 0 {
		ramUsedRatio = (mem["MemTotal"] - mem["MemAvailable"]) / mem["MemTotal"]
	}
	if ramUsedRatio < 0 {
		ramUsedRatio = 0
	}
	if ramUsedRatio > 1 {
		ramUsedRatio = 1
	}
	ramUsed := mem["MemTotal"] - mem["MemAvailable"]
	if ramUsed < 0 {
		ramUsed = 0
	}
	if ramUsed > ramTotal {
		ramUsed = ramTotal
	}
	_ = ramUsedRatio
	ramAvailable := ramTotal - ramUsed
	swapTotal := 16.0 * 1024 * 1024 // 16 GiB in KiB
	swapUsedRatio := 0.0
	if mem["SwapTotal"] > 0 {
		swapUsedRatio = (mem["SwapTotal"] - mem["SwapFree"]) / mem["SwapTotal"]
	}
	swapUsed := mem["SwapTotal"] - mem["SwapFree"]
	if swapUsed < 0 {
		swapUsed = 0
	}
	if swapUsed > swapTotal {
		swapUsed = swapTotal
	}
	_ = swapUsedRatio

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	now := time.Now()
	zone, _ := now.Zone()

	return fmt.Sprintf(
		"*🖥️ Server Information*\n\n"+
			"*System*\n"+
			"- *OS:* %s\n"+
			"- *Kernel:* %s\n"+
			"- *Hostname:* astralune-01\n"+
			"- *Arch:* linux/amd64\n"+
			"- *Time:* %s %s\n"+
			"- *System Uptime:* %s\n\n"+
			"*CPU & GPU*\n"+
			"- *Processor:* AMD Ryzen 5 5600\n"+
			"- *CPU:* 6 cores / 12 threads\n"+
			"- *CPU Load:* %s\n"+
			"- *GPU:* NVIDIA GeForce RTX 3060\n\n"+
			"*Memory*\n"+
			"- *RAM:* %s / %s (%s) DDR4\n"+
			"- *RAM Available:* %s\n"+
			"- *Swap:* %s / %s (%s)\n\n"+
			"*Storage*\n"+
			"- *SSD NVMe:* 1 TB\n"+
			"- *Home:* %s\n"+
			"- *Root:* %s\n\n"+
			"*Bot Runtime*\n"+
			"- *Go Runtime:* %s\n"+
			"- *Process RSS:* %s\n"+
			"- *Go Heap:* %s / %s sys\n"+
			"- *Goroutines:* %d\n"+
			"- *GC Cycles:* %d\n"+
			"- *Bot Uptime:* %s\n\n"+
			"*Metrics*\n%s",
		readOSPrettyName(),
		readKernelVersion(),
		now.Format("2006-01-02 15:04:05"),
		zone,
		readSystemUptime(),
		cpuLoad,
		formatKB(ramUsed),
		formatKB(ramTotal),
		percent(ramUsed, ramTotal),
		formatKB(ramAvailable),
		formatKB(swapUsed),
		formatKB(swapTotal),
		percent(swapUsed, swapTotal),
		diskUsageSized("/home/hatch", 900),
		diskUsageSized("/", 100),
		runtime.Version(),
		GetProcessRSS(),
		FormatBytes(int64(ms.Alloc)),
		FormatBytes(int64(ms.Sys)),
		runtime.NumGoroutine(),
		ms.NumGC,
		GetUptimeFormatted(),
		MetricsReport(),
	)
}

var (
	hardwareOnce    sync.Once
	cachedProcessor string
	cachedCPU       string
	cachedGPU       string
)

// GetHardwareReport caches static hardware identity (processor, CPU, GPU)
// after the first probe. CPU load stays dynamic on every call.
func GetHardwareReport() (processor, cpu, cpuLoad, gpu string) {
	hardwareOnce.Do(func() {
		cachedProcessor, cachedCPU, _, cachedGPU = getHardwareReportUncached()
	})
	cpuLoad = getCPULoad(runtime.NumCPU())
	return cachedProcessor, cachedCPU, cpuLoad, cachedGPU
}

func getCPULoad(numCPU int) string {
	cpuLoad := "N/A"
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) >= 3 {
			loadStr := fmt.Sprintf("%s, %s, %s", fields[0], fields[1], fields[2])
			isMockPRoot := len(fields) >= 5 && fields[0] == "0.00" && fields[1] == "0.00" && fields[2] == "0.00" && fields[3] == "1/1" && fields[4] == "1"
			if !isMockPRoot {
				cpuLoad = loadStr
			}
		}
	}

	if cpuLoad == "N/A" {
		totalRatio := 0.0
		validCores := 0
		for i := 0; i < numCPU; i++ {
			curP := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq/scaling_cur_freq", i)
			maxP := fmt.Sprintf("/sys/devices/system/cpu/cpu%d/cpufreq/cpuinfo_max_freq", i)
			curData, err1 := os.ReadFile(curP)
			maxData, err2 := os.ReadFile(maxP)
			if err1 == nil && err2 == nil {
				cur, _ := strconv.ParseFloat(strings.TrimSpace(string(curData)), 64)
				max, _ := strconv.ParseFloat(strings.TrimSpace(string(maxData)), 64)
				if max > 0 {
					totalRatio += (cur / max)
					validCores++
				}
			}
		}
		if validCores > 0 {
			avg := (totalRatio / float64(validCores)) * 100.0
			cpuLoad = fmt.Sprintf("%.1f%%", avg)
		} else if data, err := os.ReadFile("/proc/loadavg"); err == nil {
			fields := strings.Fields(string(data))
			if len(fields) >= 3 {
				cpuLoad = fmt.Sprintf("%s, %s, %s", fields[0], fields[1], fields[2])
			}
		}
	}

	return cpuLoad
}
