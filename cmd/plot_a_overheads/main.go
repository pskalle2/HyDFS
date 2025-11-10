package main

import (
	"encoding/csv"
	"fmt"
	"log"
	"net/rpc"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	SERVER_RPC_PORT = 12345
)

type Args struct {
	Command string
	Rate    float64
}

func callServer(command string) (string, error) {
	client, err := rpc.Dial("tcp", fmt.Sprintf("localhost:%d", SERVER_RPC_PORT))
	if err != nil {
		return "", err
	}
	defer client.Close()

	args := Args{Command: command, Rate: 0.0}
	var reply string
	err = client.Call("Server.CLI", args, &reply)
	return reply, err
}

func getFlowStats() (float64, float64, error) {
	client, err := rpc.Dial("tcp", fmt.Sprintf("localhost:%d", SERVER_RPC_PORT))
	if err != nil {
		return 0, 0, err
	}
	defer client.Close()

	var inFlow, outFlow float64
	args := Args{}

	err = client.Call("Server.GetInFlow", args, &inFlow)
	if err != nil {
		return 0, 0, err
	}

	err = client.Call("Server.GetOutFlow", args, &outFlow)
	if err != nil {
		return 0, 0, err
	}

	return inFlow, outFlow, nil
}

func resetFlowCounters() {
	getFlowStats()
	time.Sleep(100 * time.Millisecond)
	getFlowStats()
}

func waitForCommand() string {
	// This will be triggered by the bash script via file
	controlFile := "/tmp/plot_a_control.txt"

	for {
		if data, err := os.ReadFile(controlFile); err == nil {
			cmd := strings.TrimSpace(string(data))
			log.Printf("[PLOT_A] Received command: '%s'", cmd)
			os.Remove(controlFile) // Clear the file
			return cmd
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func signalReady(status string) {
	statusFile := "/tmp/plot_a_status.txt"
	err := os.WriteFile(statusFile, []byte(status), 0644)
	if err != nil {
		log.Printf("[PLOT_A] ERROR: Failed to write status file: %v", err)
	} else {
		log.Printf("[PLOT_A] Signaled status: %s", status)
	}
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.SetOutput(os.Stdout) // Ensure logs go to stdout

	if len(os.Args) != 4 {
		fmt.Println("Usage: plot_a_overheads <file_size_bytes> <run_number> <csv_file>")
		os.Exit(1)
	}

	fileSize, _ := strconv.Atoi(os.Args[1])
	runNumber, _ := strconv.Atoi(os.Args[2])
	csvFilePath := os.Args[3]

	log.Printf("[PLOT_A] Starting measurement: fileSize=%d, run=%d", fileSize, runNumber)
	log.Printf("[PLOT_A] Arguments: fileSize=%d, run=%d, csv=%s", fileSize, runNumber, csvFilePath)

	// Signal we're ready for preload
	log.Printf("[PLOT_A] About to signal READY_FOR_PRELOAD...")
	signalReady("READY_FOR_PRELOAD")
	log.Printf("[PLOT_A] Signaled READY_FOR_PRELOAD, now waiting for command...")

	// Wait for preload completion signal
	log.Printf("[PLOT_A] Waiting for PRELOAD_COMPLETE signal...")
	cmd := waitForCommand()
	log.Printf("[PLOT_A] Got command: '%s'", cmd)
	if cmd != "PRELOAD_COMPLETE" {
		log.Fatalf("Unexpected command: '%s' (expected 'PRELOAD_COMPLETE')", cmd)
	}

	log.Printf("[PLOT_A] Files preloaded, starting measurement")

	// Reset flow counters
	resetFlowCounters()
	time.Sleep(1 * time.Second)

	// Record start
	startTime := time.Now()
	startIn, startOut, _ := getFlowStats()

	log.Printf("[PLOT_A] Baseline flow: in=%.2f, out=%.2f", startIn, startOut)

	// Signal ready for failure
	signalReady("READY_FOR_FAILURE")

	// Wait for failure completion
	cmd = waitForCommand()
	if cmd != "FAILURE_COMPLETE" {
		log.Fatalf("Unexpected command: %s", cmd)
	}

	log.Printf("[PLOT_A] Node failed, waiting for re-replication...")

	// Wait for re-replication (20 seconds)
	time.Sleep(20 * time.Second)

	// Record end
	endTime := time.Now()
	endIn, endOut, _ := getFlowStats()

	reRepTime := endTime.Sub(startTime).Seconds()
	totalBandwidth := (endIn - startIn) + (endOut - startOut)
	avgBandwidth := totalBandwidth / reRepTime

	log.Printf("[PLOT_A] Measurement complete:")
	log.Printf("  Time: %.2f seconds", reRepTime)
	log.Printf("  Bandwidth: %.2f bytes/s", avgBandwidth)

	// Write to CSV
	fileExists := false
	if _, err := os.Stat(csvFilePath); err == nil {
		fileExists = true
	}

	csvFile, err := os.OpenFile(csvFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("Failed to open CSV: %v", err)
	}
	defer csvFile.Close()

	writer := csv.NewWriter(csvFile)
	defer writer.Flush()

	if !fileExists {
		writer.Write([]string{
			"File Size (bytes)",
			"File Size (KiB)",
			"Run Number",
			"Re-replication Time (s)",
			"Average Bandwidth (bytes/s)",
			"Average Bandwidth (KiB/s)",
		})
	}

	writer.Write([]string{
		fmt.Sprintf("%d", fileSize),
		fmt.Sprintf("%.2f", float64(fileSize)/1024),
		fmt.Sprintf("%d", runNumber),
		fmt.Sprintf("%.4f", reRepTime),
		fmt.Sprintf("%.2f", avgBandwidth),
		fmt.Sprintf("%.2f", avgBandwidth/1024),
	})

	signalReady("MEASUREMENT_COMPLETE")
	log.Printf("[PLOT_A] Data written to CSV")
}
