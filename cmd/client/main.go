package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"net/rpc"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	CONNECTION_TIMEOUT = 1 * time.Second
	CALL_TIMEOUT       = 1 * time.Second
	SERVER_RPC_PORT    = 12345          // This is hardcoded in the server/main.go
	CLIENT_RPC_PORT    = 12346          // Port for client to receive notifications
	SERVER_BINARY_PATH = "./bin/server" // Matches the build script
)

// arguments for cli tool (unchanged)
type Args struct {
	Command string
	Rate    float64
}

// ClientNotificationService handles incoming notifications from servers
type ClientNotificationService struct {
	mu sync.Mutex
}

type NotificationArgs struct {
	Message string
}

type NotificationReply struct {
	Success bool
}

// Notify handles notification RPC from server
func (c *ClientNotificationService) Notify(args *NotificationArgs, reply *NotificationReply) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Print the notification message to the client terminal
	fmt.Printf("\n%s\n> ", args.Message)

	reply.Success = true
	return nil
}

// RPC call function (unchanged from last time)
func CallWithTimeout(
	port int,
	args Args,
	result *string) {

	conn, err := net.DialTimeout("tcp", fmt.Sprintf("localhost:%d", port), CONNECTION_TIMEOUT)
	if err != nil {
		log.Printf("Failed to dial server localhost:%d: %s\n", port, err.Error())
		*result = "Error: Server process may not be running. Try 'start'."
		return
	}
	defer conn.Close()

	client := rpc.NewClient(conn)
	callChan := make(chan error, 1)

	go func() {
		callChan <- client.Call("Server.CLI", args, result)
	}()
	select {
	case err := <-callChan:
		if err != nil {
			log.Printf("RPC call to server localhost:%d failed: %s\n", port, err.Error())
			*result = "Error: RPC call failed."
		}
	case <-time.After(CALL_TIMEOUT):
		log.Printf("RPC call to server localhost:%d timed out\n", port)
		*result = "Error: RPC call timed out."
	}
}

// handleStart executes a background shell command to start the server
func handleStart(commandFields []string) {
	// 1. Kill any existing server process first to ensure a clean start
	exec.Command("pkill", "server").Run()
	time.Sleep(200 * time.Millisecond) // Give pkill a moment

	// 2. Get server args (e.g., -p 8788)
	serverArgs := commandFields[1:]

	// 3. Get log path (matches your build script's ~/server.log)
	homeDir, err := os.UserHomeDir()
	if err != nil {
		log.Printf("Error getting home dir: %v. Defaulting log to ./server.log", err)
		homeDir = "." // Fallback
	}
	// Note: your script uses rm -f ~/server.log, so we'll just overwrite
	logPath := filepath.Join(homeDir, "server.log")

	// 4. Form the full nohup command to run in the background
	// e.g., "nohup ./bin/server -p 8788 > ~/server.log 2>&1 &"
	cmdStr := fmt.Sprintf("nohup %s %s > %s 2>&1 &",
		SERVER_BINARY_PATH,
		strings.Join(serverArgs, " "),
		logPath)

	// 5. Execute via a shell
	cmd := exec.Command("bash", "-c", cmdStr)
	err = cmd.Start() // Use Start(), not Run(), to detach
	if err != nil {
		log.Printf("Failed to start server: %v", err)
	} else {
		log.Printf("Server start command issued. Logs should be at %s", logPath)
	}
}

// handleFail executes pkill to kill the server process
func handleFail() {
	cmd := exec.Command("pkill", "server")
	err := cmd.Run()
	if err != nil {
		// pkill returns an error if no process is found, which is fine
		log.Println("Sent kill command. (If server wasn't running, this is normal).")
	} else {
		log.Println("Sent kill command to 'server' process.")
	}
}

// handleRPC forwards the command to the running server
func handleRPC(line string, commandFields []string) {
	// --- Begin parsing logic (adapted from original client main) ---
	args := Args{}
	command := commandFields[0]

	// Special handling for append to show progress
	if command == "append" {
		if len(commandFields) >= 3 {
			fmt.Printf("\n[APPEND] Starting append operation...\n")
			fmt.Printf("  Local file: %s\n", commandFields[1])
			fmt.Printf("  HyDFS file: %s\n", commandFields[2])
			fmt.Printf("  Appending...\n")

			args.Command = line
			args.Rate = 0.0

			result := new(string)
			CallWithTimeout(SERVER_RPC_PORT, args, result)

			// Print completion based on result
			if strings.Contains(*result, "failed") || strings.Contains(*result, "Failed") {
				fmt.Printf("\n[APPEND] Failed\n")
			} else {
				fmt.Printf("\n[APPEND] Completed successfully!\n")
			}
			fmt.Println(*result) // Print the server's detailed response
			return
		}
	}

	if command == "set_drop_rate" && len(commandFields) >= 2 {
		rate, err := strconv.ParseFloat(commandFields[1], 64)
		if err != nil {
			log.Println("Invalid drop rate. Usage: set_drop_rate 0.5")
			return
		}
		args.Command = command
		args.Rate = rate
	} else {
		// Send the entire line as the command for the server to parse
		// This handles "list_mem", "status", "switch(gossip,suspect)", etc.
		args.Command = line
		args.Rate = 0.0 // Default, not used by other commands
	}
	// --- End parsing logic ---

	result := new(string)
	CallWithTimeout(SERVER_RPC_PORT, args, result)
	fmt.Println(*result) // Print the server's response
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	// Start RPC server for receiving notifications from replicas
	notificationService := new(ClientNotificationService)
	rpc.Register(notificationService)

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", CLIENT_RPC_PORT))
	if err != nil {
		log.Printf("Warning: Failed to start client notification listener: %v", err)
	} else {
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					continue
				}
				go rpc.ServeConn(conn)
			}
		}()
		log.Printf("Client notification service listening on port %d", CLIENT_RPC_PORT)
	}

	fmt.Println("Interactive Client Terminal")
	fmt.Println("---------------------------")
	fmt.Println("Available local commands: start, fail, exit/quit")
	fmt.Println("Server commands: list_mem, status, leave, etc.")
	fmt.Println("HyDFS commands: create, get, append, merge, ls, liststore, getfromreplica, list_mem_ids")

	// Start the Read-Eval-Print Loop (REPL)
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("\n> ")

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			fmt.Print("> ")
			continue
		}

		commandFields := strings.Fields(line)
		command := commandFields[0]

		switch command {
		case "start":
			handleStart(commandFields)
		case "fail":
			handleFail()
		case "exit", "quit":
			fmt.Println("Exiting client...")
			os.Exit(0)
		default:
			handleRPC(line, commandFields)
		}

		fmt.Print("> ")
	}

	if err := scanner.Err(); err != nil {
		log.Fatalf("Error reading from stdin: %v", err)
	}
}
