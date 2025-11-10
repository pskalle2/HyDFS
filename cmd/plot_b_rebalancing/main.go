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
	controlFile := "/tmp/plot_b_control.txt"

	for {
		if data, err := os.ReadFile(controlFile); err == nil {
			cmd := strings.TrimSpace(string(data))
			log.Printf("[PLOT_B] Received command: '%s'", cmd)
			os.Remove(controlFile)
			return cmd
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func signalReady(status string) {
	statusFile := "/tmp/plot_b_status.txt"
	err := os.WriteFile(statusFile, []byte(status), 0644)
	if err != nil {
		log.Printf("[PLOT_B] ERROR: Failed to write status file: %v", err)
	} else {
		log.Printf("[PLOT_B] Signaled status: %s", status)
	}
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.SetOutput(os.Stdout)

	if len(os.Args) != 4 {
		fmt.Println("Usage: plot_b_rebalancing <num_files> <run_number> <csv_file>")
		os.Exit(1)
	}

	numFiles, _ := strconv.Atoi(os.Args[1])
	runNumber, _ := strconv.Atoi(os.Args[2])
	csvFilePath := os.Args[3]

	log.Printf("[PLOT_B] Starting measurement: numFiles=%d, run=%d", numFiles, runNumber)

	// Signal we're ready for preload
	signalReady("READY_FOR_PRELOAD")

	// Wait for preload completion signal
	log.Printf("[PLOT_B] Waiting for PRELOAD_COMPLETE signal...")
	cmd := waitForCommand()
	if cmd != "PRELOAD_COMPLETE" {
		log.Fatalf("Unexpected command: '%s' (expected 'PRELOAD_COMPLETE')", cmd)
	}

	log.Printf("[PLOT_B] Files preloaded, preparing for new node addition")

	// Reset flow counters
	resetFlowCounters()
	time.Sleep(1 * time.Second)

	// Record start
	startTime := time.Now()
	startIn, startOut, _ := getFlowStats()

	log.Printf("[PLOT_B] Baseline flow: in=%.2f, out=%.2f", startIn, startOut)

	// Signal ready for node addition
	signalReady("READY_FOR_NODE_JOIN")

	// Wait for node join completion
	cmd = waitForCommand()
	if cmd != "NODE_JOIN_COMPLETE" {
		log.Fatalf("Unexpected command: %s", cmd)
	}

	log.Printf("[PLOT_B] New node joined, waiting for rebalancing...")

	// Wait for rebalancing (30 seconds - longer than re-replication)
	time.Sleep(30 * time.Second)

	// Record end
	endTime := time.Now()
	endIn, endOut, _ := getFlowStats()

	rebalanceTime := endTime.Sub(startTime).Seconds()
	totalBandwidth := (endIn - startIn) + (endOut - startOut)
	avgBandwidth := totalBandwidth / rebalanceTime

	log.Printf("[PLOT_B] Measurement complete:")
	log.Printf("  Time: %.2f seconds", rebalanceTime)
	log.Printf("  Bandwidth: %.2f bytes/s", avgBandwidth)
	log.Printf("  Total bandwidth: %.2f bytes", totalBandwidth)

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
			"Number of Files",
			"Total Data (MiB)",
			"Run Number",
			"Rebalancing Time (s)",
			"Average Bandwidth (bytes/s)",
			"Average Bandwidth (KiB/s)",
			"Total Bandwidth (bytes)",
		})
	}

	totalDataMiB := float64(numFiles*128) / 1024.0 // 128 KiB per file

	writer.Write([]string{
		fmt.Sprintf("%d", numFiles),
		fmt.Sprintf("%.2f", totalDataMiB),
		fmt.Sprintf("%d", runNumber),
		fmt.Sprintf("%.4f", rebalanceTime),
		fmt.Sprintf("%.2f", avgBandwidth),
		fmt.Sprintf("%.2f", avgBandwidth/1024),
		fmt.Sprintf("%.2f", totalBandwidth),
	})

	signalReady("MEASUREMENT_COMPLETE")
	log.Printf("[PLOT_B] Data written to CSV")
}
