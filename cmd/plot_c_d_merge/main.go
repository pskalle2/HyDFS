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

func waitForCommand() string {
	controlFile := "/tmp/plot_c_control.txt"

	for {
		if data, err := os.ReadFile(controlFile); err == nil {
			cmd := strings.TrimSpace(string(data))
			log.Printf("[PLOT_C] Received command: '%s'", cmd)
			os.Remove(controlFile)
			return cmd
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func signalReady(status string) {
	statusFile := "/tmp/plot_c_status.txt"
	err := os.WriteFile(statusFile, []byte(status), 0644)
	if err != nil {
		log.Printf("[PLOT_C] ERROR: Failed to write status file: %v", err)
	} else {
		log.Printf("[PLOT_C] Signaled status: %s", status)
	}
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.SetOutput(os.Stdout)

	if len(os.Args) != 5 {
		fmt.Println("Usage: plot_c_merge <num_clients> <append_size_bytes> <trial_num> <csv_file>")
		os.Exit(1)
	}

	numClients, _ := strconv.Atoi(os.Args[1])
	appendSize, _ := strconv.Atoi(os.Args[2])
	trialNum, _ := strconv.Atoi(os.Args[3])
	csvFilePath := os.Args[4]

	log.Printf("[PLOT_C] Starting: clients=%d, appendSize=%d, trial=%d", numClients, appendSize, trialNum)

	// Signal ready for initial file creation
	signalReady("READY_FOR_INITIAL_FILE")

	// Wait for initial file creation
	cmd := waitForCommand()
	if cmd != "INITIAL_FILE_CREATED" {
		log.Fatalf("Unexpected command: '%s' (expected 'INITIAL_FILE_CREATED')", cmd)
	}

	log.Printf("[PLOT_C] Initial file created, ready for appends")

	// Signal ready for concurrent appends
	signalReady("READY_FOR_APPENDS")

	// Wait for appends to complete
	cmd = waitForCommand()
	if cmd != "APPENDS_COMPLETE" {
		log.Fatalf("Unexpected command: '%s' (expected 'APPENDS_COMPLETE')", cmd)
	}

	log.Printf("[PLOT_C] Appends complete, starting first merge")

	// Measure first merge time
	signalReady("STARTING_FIRST_MERGE")
	startTime := time.Now()
	reply, err := callServer("merge testfile")
	firstMergeTime := time.Since(startTime).Seconds()

	if err != nil {
		log.Fatalf("First merge failed: %v", err)
	}
	log.Printf("[PLOT_C] First merge completed in %.4f seconds: %s", firstMergeTime, reply)

	// Small delay before second merge
	time.Sleep(1 * time.Second)

	// Measure second merge time (Experiment D)
	log.Printf("[PLOT_C] Starting second merge (Experiment D)")
	signalReady("STARTING_SECOND_MERGE")
	startTime = time.Now()
	reply, err = callServer("merge testfile")
	secondMergeTime := time.Since(startTime).Seconds()

	if err != nil {
		log.Fatalf("Second merge failed: %v", err)
	}
	log.Printf("[PLOT_C] Second merge completed in %.4f seconds: %s", secondMergeTime, reply)

	// Write results to CSV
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
			"Num_Clients",
			"Append_Size_Bytes",
			"Append_Size_KiB",
			"Trial",
			"First_Merge_Time_s",
			"Second_Merge_Time_s",
		})
	}

	writer.Write([]string{
		fmt.Sprintf("%d", numClients),
		fmt.Sprintf("%d", appendSize),
		fmt.Sprintf("%.1f", float64(appendSize)/1024),
		fmt.Sprintf("%d", trialNum),
		fmt.Sprintf("%.4f", firstMergeTime),
		fmt.Sprintf("%.4f", secondMergeTime),
	})

	signalReady("MEASUREMENT_COMPLETE")
	log.Printf("[PLOT_C] Data written to CSV")
}
